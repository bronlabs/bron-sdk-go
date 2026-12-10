package types

type AddressBookRecord struct {
	AccountIDs *[]string `json:"accountIds,omitempty"`
	ActivatedAt *string `json:"activatedAt,omitempty"`
	Address *string `json:"address,omitempty"`
	ArchivedAt *string `json:"archivedAt,omitempty"`
	ArchivedBy *string `json:"archivedBy,omitempty"`
	CreatedAt string `json:"createdAt"`
	CreatedBy *string `json:"createdBy,omitempty"`
	Email *string `json:"email,omitempty"`
	ExternalID string `json:"externalId"`
	IsFavorite *bool `json:"isFavorite,omitempty"`
	Labels *[]string `json:"labels,omitempty"`
	LastUsedAt *string `json:"lastUsedAt,omitempty"`
	Memo *string `json:"memo,omitempty"`
	Name string `json:"name"`
	NetworkID *string `json:"networkId,omitempty"`
	Note *string `json:"note,omitempty"`
	RecordID string `json:"recordId"`
	RecordType RecordType `json:"recordType"`
	Status RecordStatus `json:"status"`
	Tag *string `json:"tag,omitempty"`
	UpdatedAt *string `json:"updatedAt,omitempty"`
	UpdatedBy *string `json:"updatedBy,omitempty"`
	WorkspaceID string `json:"workspaceId"`
}
