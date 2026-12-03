package models

import "time"

// Membership links a central staff identity to a tenant. It lives in the central database.
type Membership struct {
	ID        int64            `json:"id"`
	TenantID  int64            `json:"tenant_id"`
	UserID    int64            `json:"user_id"`
	Role      MembershipRole   `json:"role"`
	Status    MembershipStatus `json:"status" db:",default"`
	InvitedBy *int64           `json:"invited_by"`
	JoinedAt  *time.Time       `json:"joined_at"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`

	Tenant *Tenant `json:"tenant,omitzero" model:"belongs_to"`
	User   *User   `json:"user,omitzero" model:"belongs_to"`
}

func (Membership) TableName() string { return "core_memberships" }

type MembershipRole string

const (
	OwnerRole MembershipRole = "owner"
	AdminRole MembershipRole = "admin"
)

type MembershipStatus string

const (
	MembershipInvited     MembershipStatus = "invited"
	MembershipActive      MembershipStatus = "active"
	MembershipDeactivated MembershipStatus = "deactivated"
)
