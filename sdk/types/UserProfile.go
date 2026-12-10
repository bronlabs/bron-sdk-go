package types

type UserProfile struct {
	Name *string `json:"name,omitempty"`
	UserID string `json:"userId"`
}
