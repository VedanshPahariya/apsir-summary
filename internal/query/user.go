package query

import (
	"context"
	"database/sql"
)

// LocalUser is the cached profile of the signed-in user (no secrets).
type LocalUser struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Phone    string `json:"phone"`
}

// LocalUser reads local_user.
func (q Queries) LocalUser(ctx context.Context, id string) (LocalUser, error) {
	var u LocalUser
	var name, username, phone sql.NullString
	err := q.DB.Reader().QueryRowContext(ctx, "SELECT id, name, username, phone FROM local_user WHERE id = ?", id).Scan(&u.ID, &name, &username, &phone)
	u.Name, u.Username, u.Phone = name.String, username.String, phone.String
	return u, err
}
