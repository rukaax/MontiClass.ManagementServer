package store

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"monticlass/backend/internal/model"
)

const userCols = `id, username, password_hash, display_name, email, role, permissions,
                  disabled, oidc_subject, created_at, updated_at`

func scanUser(row pgx.Row) (*model.User, error) {
	var u model.User
	var perms []byte
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.DisplayName, &u.Email,
		&u.Role, &perms, &u.Disabled, &u.OIDCSubject, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(perms, &u.Permissions)
	if u.Permissions == nil {
		u.Permissions = []string{}
	}
	return &u, nil
}

func (s *Store) FindUser(ctx context.Context, username string) (*model.User, error) {
	return scanUser(s.PG.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE username = $1`, username))
}

func (s *Store) FindUserByID(ctx context.Context, id int64) (*model.User, error) {
	return scanUser(s.PG.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

func (s *Store) ListUsers(ctx context.Context) ([]model.User, error) {
	rows, err := s.PG.Query(ctx, `SELECT `+userCols+` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.User, 0, 16)
	for rows.Next() {
		var u model.User
		var perms []byte
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.DisplayName, &u.Email,
			&u.Role, &perms, &u.Disabled, &u.OIDCSubject, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(perms, &u.Permissions)
		if u.Permissions == nil {
			u.Permissions = []string{}
		}
		u.PasswordHash = ""
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) CreateUser(ctx context.Context, u model.User) (int64, error) {
	perms, _ := json.Marshal(u.Permissions)
	var id int64
	err := s.PG.QueryRow(ctx, `
	  INSERT INTO users (username, password_hash, display_name, email, role, permissions, disabled, oidc_subject)
	  VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		u.Username, u.PasswordHash, u.DisplayName, u.Email, u.Role, perms, u.Disabled, u.OIDCSubject).Scan(&id)
	return id, err
}

func (s *Store) UpdateUser(ctx context.Context, u model.User, newPassword string) error {
	perms, _ := json.Marshal(u.Permissions)
	// permissions 为 nil 时（前端没传）不要清空，保留原值
	var pv any
	if u.Permissions != nil {
		pv = perms
	}
	if newPassword != "" {
		_, err := s.PG.Exec(ctx, `
		  UPDATE users SET display_name=$2, email=$3,
		                   role=COALESCE(NULLIF($4,''), role),
		                   permissions=COALESCE($5, permissions),
		                   disabled=$6, password_hash=$7, updated_at=now()
		   WHERE id=$1`, u.ID, u.DisplayName, u.Email, u.Role, pv, u.Disabled, newPassword)
		return err
	}
	_, err := s.PG.Exec(ctx, `
	  UPDATE users SET display_name=$2, email=$3,
	                   role=COALESCE(NULLIF($4,''), role),
	                   permissions=COALESCE($5, permissions),
	                   disabled=$6, updated_at=now()
	   WHERE id=$1`, u.ID, u.DisplayName, u.Email, u.Role, pv, u.Disabled)
	return err
}

func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	_, err := s.PG.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	return err
}

// UpsertOIDCUser 首次 SSO 登录时自动建档，角色默认 viewer。
func (s *Store) UpsertOIDCUser(ctx context.Context, subject, email, name string) (*model.User, error) {
	u, err := scanUser(s.PG.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE oidc_subject = $1`, subject))
	if err == nil {
		return u, nil
	}
	if err != pgx.ErrNoRows {
		return nil, err
	}
	if email != "" {
		if u, err = scanUser(s.PG.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE email = $1`, email)); err == nil {
			_, _ = s.PG.Exec(ctx, `UPDATE users SET oidc_subject = $2 WHERE id = $1`, u.ID, subject)
			u.OIDCSubject = &subject
			return u, nil
		}
	}
	username := email
	if username == "" {
		username = "sso-" + subject
	}
	return scanUser(s.PG.QueryRow(ctx, `
	  INSERT INTO users (username, display_name, email, role, permissions, oidc_subject)
	  VALUES ($1,$2,$3,'viewer','[]'::jsonb,$4) RETURNING `+userCols,
		username, name, email, subject))
}
