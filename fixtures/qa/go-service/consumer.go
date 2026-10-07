package main

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// Message is one entry of the orders stream.
type Message struct {
	ID     string
	Fields map[string]string
}

// Stream is the part of a Redis stream consumer group the service needs.
type Stream interface {
	Read(ctx context.Context) ([]Message, error)
	Ack(ctx context.Context, id string) error
}

// Consume handles batches until ctx ends. A message that cannot be handled is acknowledged and logged so it does not block the stream.
func Consume(ctx context.Context, s Stream, svc *Service) error {
	for ctx.Err() == nil {
		batch, err := s.Read(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			log.Printf("stream read failed: %v", err)
			time.Sleep(time.Second)
			continue
		}
		for _, m := range batch {
			if err := svc.Handle(ctx, m.Fields); err != nil {
				log.Printf("message %s skipped: %v", m.ID, err)
			}
			if err := s.Ack(ctx, m.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

type redisStream struct {
	c                    redis.UniversalClient
	key, group, consumer string
}

func newRedisStream(addr, key, group, consumer string) (*redisStream, error) {
	c := redis.NewUniversalClient(&redis.UniversalOptions{Addrs: []string{addr}})
	err := c.XGroupCreateMkStream(context.Background(), key, group, "0").Err()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		return nil, err
	}
	return &redisStream{c: c, key: key, group: group, consumer: consumer}, nil
}

func (r *redisStream) Read(ctx context.Context) ([]Message, error) {
	res, err := r.c.XReadGroup(ctx, &redis.XReadGroupArgs{Group: r.group, Consumer: r.consumer, Streams: []string{r.key, ">"}, Count: 10, Block: 2 * time.Second}).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Message
	for _, s := range res {
		for _, m := range s.Messages {
			fields := map[string]string{}
			for k, v := range m.Values {
				if str, ok := v.(string); ok {
					fields[k] = str
				}
			}
			out = append(out, Message{ID: m.ID, Fields: fields})
		}
	}
	return out, nil
}

func (r *redisStream) Ack(ctx context.Context, id string) error {
	return r.c.XAck(ctx, r.key, r.group, id).Err()
}
