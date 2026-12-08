// Package user provides the Postgres user repository.
package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrUsernameExists = errors.New("a user with that name already exists")
	ErrUserHasOrders  = errors.New("cannot delete a user who owns orders")
)

type PostgresUserRepo struct{ DB *gorm.DB }

func NewPostgresUserRepo(db *gorm.DB) repository.User { return &PostgresUserRepo{DB: db} }

func (r *PostgresUserRepo) LookupAccounts(ctx context.Context, seek *repository.PageSeekOptions, accountID *uint) (_ []models.AccountOption, _ int64, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	query := r.DB.WithContext(ctx).Model(&models.User{})
	if accountID != nil {
		query = query.Where("id = ?", *accountID)
	}
	query, err = repository.ApplyListFilters(query, seek, repository.ListUsers)
	if err != nil {
		return nil, 0, err
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	query, err = repository.ApplyListPage(query, seek, repository.ListUsers)
	if err != nil {
		return nil, 0, err
	}
	accounts := make([]models.AccountOption, 0)
	if err := query.Select("id", "name").Find(&accounts).Error; err != nil {
		return nil, 0, err
	}
	return accounts, count, nil
}

func (r *PostgresUserRepo) Count(ctx context.Context, seek *repository.PageSeekOptions) (_ int64, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	query, err := repository.ApplyListFilters(r.DB.WithContext(ctx).Model(&models.User{}), seek, repository.ListUsers)
	if err != nil {
		return 0, err
	}
	var count int64
	err = query.Count(&count).Error
	return count, err
}

func (r *PostgresUserRepo) Fetch(ctx context.Context, seek *repository.PageSeekOptions) (_ []*models.User, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	query, err := repository.ApplyListFilters(r.DB.WithContext(ctx).Model(&models.User{}), seek, repository.ListUsers)
	if err != nil {
		return nil, err
	}
	users := make([]*models.User, 0)
	query, err = repository.ApplyListPage(query, seek, repository.ListUsers)
	if err != nil {
		return nil, err
	}
	if err := query.Find(&users).Error; err != nil {
		return nil, err
	}
	if seek.Direction == repository.SeekDirectionBefore {
		for i, j := 0, len(users)-1; i < j; i, j = i+1, j-1 {
			users[i], users[j] = users[j], users[i]
		}
	}
	return users, nil
}

func (r *PostgresUserRepo) Exists(ctx context.Context, id uint) (_ bool, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	var count int64
	err = r.DB.WithContext(ctx).Model(&models.User{}).Where("id = ?", id).Count(&count).Error
	return count > 0, err
}

func (r *PostgresUserRepo) GetByID(ctx context.Context, id uint) (_ *models.User, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	var user models.User
	if err := r.DB.WithContext(ctx).First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *PostgresUserRepo) GetByUsername(ctx context.Context, name string) (_ *models.User, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	var user models.User
	if err := r.DB.WithContext(ctx).Where("name = ?", name).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func userWriteError(err error) error {
	var pgError interface{ SQLState() string }
	if errors.As(err, &pgError) {
		switch pgError.SQLState() {
		case "23505":
			return ErrUsernameExists
		case "23503":
			return ErrUserHasOrders
		}
	}
	return err
}

func (r *PostgresUserRepo) Create(ctx context.Context, u *models.User) (_ uint, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	u.Version = 1
	u.AuthVersion = 1
	if err := r.DB.WithContext(ctx).Create(u).Error; err != nil {
		return 0, userWriteError(err)
	}
	return u.ID, nil
}

func (r *PostgresUserRepo) Update(ctx context.Context, u *models.User, fields []string) (_ *models.User, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	if u.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	if err := models.ValidateVersion(u.Version); err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		fields = []string{"name", "password", "role"}
	}
	updates := make(map[string]interface{}, len(fields))
	for _, field := range fields {
		switch field {
		case "name":
			updates["name"] = u.Name
		case "role":
			updates["role"] = u.Role
		case "password":
			// A blank password means retain the existing hash, including partial updates.
			if u.Password != "" {
				updates["password"] = u.Password
			}
		default:
			return nil, fmt.Errorf("field name is invalid: %s", field)
		}
	}
	var updated models.User
	err = r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&updated, u.ID).Error; err != nil {
			return err
		}
		if updated.Version != u.Version || updated.Version >= models.MaxVersion {
			return repository.ErrConflict
		}
		password, passwordSelected := updates["password"]
		role, roleSelected := updates["role"]
		if (passwordSelected && password != updated.Password) || (roleSelected && role != updated.Role) {
			if updated.AuthVersion < 1 || updated.AuthVersion >= models.MaxVersion {
				return repository.ErrConflict
			}
			// Commit the credential/permission change and revocation together.
			// A combined password and role update advances the session revision once.
			updates["auth_version"] = updated.AuthVersion + 1
		}
		updates["version"] = updated.Version + 1
		if len(updates) > 0 {
			if err := tx.Model(&updated).Updates(updates).Error; err != nil {
				return userWriteError(err)
			}
		}
		return tx.First(&updated, u.ID).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *PostgresUserRepo) Delete(ctx context.Context, id uint, version int64) (err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	if err := models.ValidateVersion(version); err != nil {
		return err
	}
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, id).Error; err != nil {
			return err
		}
		if user.Version != version {
			return repository.ErrConflict
		}
		var count int64
		if err := tx.Model(&models.Order{}).Where("owner_id = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrUserHasOrders
		}
		return userWriteError(tx.Unscoped().Delete(&user).Error)
	})
}

func (r *PostgresUserRepo) HashPassword(u *models.User, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u.Password = string(hash)
	return nil
}

func (r *PostgresUserRepo) CheckPassword(u *models.User, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password))
}
