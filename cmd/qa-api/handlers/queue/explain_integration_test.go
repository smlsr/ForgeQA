//go:build integration

package queue

import (
	"context"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
)

func TestWork_ExplainShowsTheListUsesTheQueueIndexes(t *testing.T) {
	env := dbtest.New(t)
	cases := map[string]Filter{
		"all":        {Limit: 51},
		"state":      {Limit: 51, State: common.WorkStateRunning},
		"keyset":     {Limit: 51, After: &Position{UpdatedAt: time.Now(), ID: "w"}},
		"state+page": {Limit: 51, State: common.WorkStateKickedBack, After: &Position{UpdatedAt: time.Now(), ID: "w"}},
	}
	for name, f := range cases {
		query, args := buildListQuery(dbtest.ProjectHOS, f)
		var lines []string
		err := env.DB.WithTenant(context.Background(), dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
			if err := tx.Exec("SET LOCAL enable_seqscan = off").Error; err != nil {
				return err
			}
			return tx.Raw("EXPLAIN "+query, args...).Scan(&lines).Error
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		plan := strings.Join(lines, "\n")
		if !strings.Contains(plan, "qa_work_queue_") || strings.Contains(plan, "Seq Scan on qa_work_queue") {
			t.Errorf("%s: the list does not run on a qa_work_queue index:\n%s", name, plan)
		}
	}
}
