package store

import (
	"errors"
	"provisioner/internal/models"
	"time"

	"github.com/MelloB1989/karma/utils"
	"github.com/MelloB1989/karma/v2/orm"
)

var (
	ErrNotFound       = errors.New("store not found")
	ErrQuotaReached   = errors.New("store quota reached")
	ErrNotOwner       = errors.New("not the store owner")
	ErrNotMutable     = errors.New("store is not in a mutable state")
	ErrStoreNameTaken = errors.New("store name already exists")
)

const (
	MaxStoresPerUser = 5
)

func CreateStore(store models.Store) error {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	store.Id = utils.GenerateID()
	store.CreatedAt = time.Now()
	store.UpdatedAt = time.Now()

	return storeDB.Insert(&store)
}

func StoreNameExists(name string) (bool, error) {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	var stores []models.Store
	if err := storeDB.GetByFieldEquals("Name", name).Scan(&stores); err != nil {
		return false, err
	}
	return len(stores) > 0, nil
}

func EnsureUniqueStoreName(name string) error {
	exists, err := StoreNameExists(name)
	if err != nil {
		return err
	}
	if exists {
		return ErrStoreNameTaken
	}
	return nil
}

func GetStore(id string) (*models.Store, error) {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	var s []models.Store
	if err := storeDB.GetByFieldEquals("Id", id).Scan(&s); err != nil {
		return nil, err
	}
	if len(s) == 0 {
		return nil, ErrNotFound
	}

	return &s[0], nil
}

func GetStoreForUser(id, userID string) (*models.Store, error) {
	store, err := GetStore(id)
	if err != nil {
		return nil, err
	}
	if store.UserId != userID {
		return nil, ErrNotOwner
	}
	return store, nil
}

func GetStoresByUser(userID string) ([]models.Store, error) {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	var stores []models.Store
	if err := storeDB.GetByFieldEquals("UserId", userID).Scan(&stores); err != nil {
		return nil, err
	}
	return stores, nil
}

func GetStores() ([]models.Store, error) {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	var stores []models.Store
	if err := storeDB.GetAll().Scan(&stores); err != nil {
		return nil, err
	}
	return stores, nil
}

func CountStoresByUser(userID string) (int, error) {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	count, err := storeDB.GetCount(map[string]any{
		"UserId": userID,
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

func CheckQuota(userID string) error {
	count, err := CountStoresByUser(userID)
	if err != nil {
		return err
	}
	if count >= MaxStoresPerUser {
		return ErrQuotaReached
	}
	return nil
}

func UpdateStoreStatus(id string, status models.StoreStatus, errMsg string) error {
	store, err := GetStore(id)
	if err != nil {
		return err
	}

	store.Status = status
	store.ErrorMessage = errMsg
	store.UpdatedAt = time.Now()

	return UpdateStore(*store)
}

func UpdateStoreVersion(id, version string) error {
	store, err := GetStore(id)
	if err != nil {
		return err
	}

	store.Version = version
	store.UpdatedAt = time.Now()

	return UpdateStore(*store)
}

func DeleteStore(id string) error {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	if _, err := storeDB.DeleteByPrimaryKey(id); err != nil {
		return err
	}
	return nil
}

func UpdateStore(store models.Store) error {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	store.UpdatedAt = time.Now()

	if err := storeDB.Update(&store, store.Id); err != nil {
		return err
	}
	return nil
}

func GetStoreByNamespace(namespace string) (*models.Store, error) {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	var stores []models.Store
	if err := storeDB.GetByFieldEquals("Namespace", namespace).Scan(&stores); err != nil {
		return nil, err
	}
	if len(stores) == 0 {
		return nil, ErrNotFound
	}
	return &stores[0], nil
}

func GetStoreByHelmRelease(release string) (*models.Store, error) {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	var stores []models.Store
	if err := storeDB.GetByFieldEquals("HelmRelease", release).Scan(&stores); err != nil {
		return nil, err
	}
	if len(stores) == 0 {
		return nil, ErrNotFound
	}
	return &stores[0], nil
}

func ValidateMutable(store *models.Store) error {
	if !store.Status.IsMutable() {
		return ErrNotMutable
	}
	return nil
}

func GetActiveStoresByUser(userID string) ([]models.Store, error) {
	stores, err := GetStoresByUser(userID)
	if err != nil {
		return nil, err
	}

	active := make([]models.Store, 0)
	for _, s := range stores {
		if s.Status != models.StoreStatusDeleted {
			active = append(active, s)
		}
	}
	return active, nil
}

func CountActiveStoresByUser(userID string) (int, error) {
	stores, err := GetActiveStoresByUser(userID)
	if err != nil {
		return 0, err
	}
	return len(stores), nil
}

func CheckActiveQuota(userID string) error {
	count, err := CountActiveStoresByUser(userID)
	if err != nil {
		return err
	}
	if count >= MaxStoresPerUser {
		return ErrQuotaReached
	}
	return nil
}

func GetStoresWithStatus(status models.StoreStatus) ([]models.Store, error) {
	storeDB := orm.Load(&models.Store{})
	defer storeDB.Close()

	var stores []models.Store
	if err := storeDB.GetByFieldEquals("Status", string(status)).Scan(&stores); err != nil {
		return nil, err
	}
	return stores, nil
}
