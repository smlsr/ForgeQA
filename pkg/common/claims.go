package common

// Claims is the identity an UnpackToken yields for one request. Tenant comes
// only from here: a tenant_id or project_id in a request body is ignored.
type Claims struct {
	TenantID    string   `json:"tenantId" desc:"Tenant the caller belongs to. Required; an empty tenant is a 401."`
	SubTenantID string   `json:"subTenantId" desc:"Optional sub-tenant. Empty means the whole tenant."`
	Subject     string   `json:"subject" desc:"User or service id the token was issued to."`
	Roles       []Role   `json:"roles" desc:"Roles held by the caller; a route allows a subset of them."`
	ProjectIDs  []string `json:"projectIds" desc:"Projects the caller may act in. Empty means every project of the tenant, for platform_admin only."`
	Exp         int64    `json:"exp" desc:"Expiry as Unix seconds since the epoch (UTC)."`
}

// HasRole reports whether the claims carry role r.
func (c Claims) HasRole(r Role) bool {
	for _, have := range c.Roles {
		if have == r {
			return true
		}
	}
	return false
}
