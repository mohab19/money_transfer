package Services

import (
	"errors"
	"sort"

	AccountEntities "github.com/mohab19/money_transfer/Domains/Accounts/Entities"
	AccountRepo "github.com/mohab19/money_transfer/Domains/Accounts/Repositories"
)

type TransferService struct{}

var transferServiceInstance *TransferService

func TransferServiceInstance() *TransferService {
	if transferServiceInstance == nil {
		transferServiceInstance = &TransferService{}
	}
	return transferServiceInstance
}

func (s *TransferService) Transfer(fromID, toID string, amount int) error {
	if fromID == toID {
		return errors.New("cannot transfer to the same account")
	}

	if amount <= 0 {
		return errors.New("transfer amount must be greater than zero")
	}

	from, err := AccountRepo.GetAccount(fromID)
	if err != nil {
		return errors.New("sender account not found")
	}

	to, err := AccountRepo.GetAccount(toID)
	if err != nil {
		return errors.New("receiver account not found")
	}

	// Consistent locking order by account ID to avoid deadlocks
	ordered := []*AccountEntities.Account{from, to}
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].ID < ordered[j].ID
	})

	ordered[0].Lock()
	ordered[1].Lock()
	defer ordered[1].Unlock()
	defer ordered[0].Unlock()

	// Check funds
	if from.Balance < amount {
		return errors.New("insufficient balance")
	}

	// Perform transfer
	from.Balance -= amount
	to.Balance += amount

	return nil
}
