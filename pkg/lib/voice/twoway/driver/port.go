package driver

import (
	"context"
	"fmt"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Port adapts Driver to ports.TwowayDriver. The route of the port spec is the
// Dest of a catalog row.
type Port struct {
	driver  *Driver
	catalog *Catalog
}

var _ ports.TwowayDriver = (*Port)(nil)

// NewPort returns the port adapter over a driver and its route catalog.
func NewPort(d *Driver, c *Catalog) *Port { return &Port{driver: d, catalog: c} }

// Run implements ports.TwowayDriver. An empty route is ErrInvalid and a route
// the catalog does not list is ErrNotFound.
func (p *Port) Run(ctx context.Context, session ports.Session, spec common.TwowayRunSpec) (common.TwowayRunResult, error) {
	if spec.Route == "" {
		return common.TwowayRunResult{}, fmt.Errorf("%w: route is required", ports.ErrInvalid)
	}
	route, ok := p.catalog.Lookup(spec.Route)
	if !ok {
		return common.TwowayRunResult{}, fmt.Errorf("%w: route %q is not in the catalog", ports.ErrNotFound, spec.Route)
	}
	res, err := p.driver.Run(ctx, session, RunSpec{
		Route: route, WavKey: spec.WavKey, TemplateKey: spec.TemplateKey, Bucket: spec.Bucket,
		OutPrefix: spec.OutPrefix, Timeout: time.Duration(spec.TimeoutSec) * time.Second,
	})
	if err != nil {
		return common.TwowayRunResult{}, err
	}
	return res.TwowayRunResult, nil
}
