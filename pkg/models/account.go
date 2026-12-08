package models

// AccountOption is the public account label used to choose an order owner.
// Keep this projection separate from User so account lookup cannot expose role,
// password, revision, or persistence metadata.
type AccountOption struct {
	ID   uint   `json:"ID"`
	Name string `json:"name"`
}
