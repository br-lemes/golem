package cache

import (
	"database/sql"

	"github.com/br-lemes/golem/pkg/models"
	"gorm.io/gorm/clause"
)

const combatSimulationBatchSize = 256

type CombatSimulationBatch struct {
	pending  map[string]models.CombatSimulation
	lookup   *sql.Stmt
	prepared bool
}

func NewCombatSimulationBatch() *CombatSimulationBatch {
	return &CombatSimulationBatch{
		pending: make(map[string]models.CombatSimulation),
	}
}

func (batch *CombatSimulationBatch) Get(key string, version int) (models.CombatSimulation, bool) {
	if batch != nil {
		simulation, found := batch.pending[key]
		if found && simulation.Version == version {
			return simulation, true
		}
		if !batch.prepared && simulationDB != nil {
			batch.prepared = true
			database, err := simulationDB.DB()
			if err == nil {
				batch.lookup, _ = database.Prepare("SELECT key, version, score, created_at, updated_at FROM combat_simulations WHERE key = ? AND version = ? LIMIT 1")
			}
		}
		if batch.lookup != nil {
			err := batch.lookup.QueryRow(key, version).Scan(&simulation.Key, &simulation.Version, &simulation.Score, &simulation.CreatedAt, &simulation.UpdatedAt)
			if err == nil {
				return simulation, true
			}
			if err == sql.ErrNoRows {
				return models.CombatSimulation{}, false
			}
		}
	}
	return GetCombatSimulation(key, version)
}

func (batch *CombatSimulationBatch) Close() {
	if batch == nil {
		return
	}
	batch.Flush()
	if batch.lookup != nil {
		_ = batch.lookup.Close()
		batch.lookup = nil
	}
}

func (batch *CombatSimulationBatch) Save(simulation models.CombatSimulation) {
	if batch == nil {
		SaveCombatSimulation(simulation)
		return
	}
	if simulationDB == nil {
		return
	}
	batch.pending[simulation.Key] = simulation
	if len(batch.pending) >= combatSimulationBatchSize {
		batch.Flush()
	}
}

func (batch *CombatSimulationBatch) Flush() {
	if batch == nil || simulationDB == nil || len(batch.pending) == 0 {
		return
	}
	simulations := make([]models.CombatSimulation, 0, len(batch.pending))
	for _, simulation := range batch.pending {
		simulations = append(simulations, simulation)
	}
	result := simulationDB.Clauses(clause.OnConflict{UpdateAll: true}).CreateInBatches(simulations, combatSimulationBatchSize)
	if result.Error != nil {
		for _, simulation := range simulations {
			SaveCombatSimulation(simulation)
		}
	}
	clear(batch.pending)
}

func GetCombatSimulation(key string, version int) (models.CombatSimulation, bool) {
	if simulationDB == nil {
		return models.CombatSimulation{}, false
	}
	var simulation models.CombatSimulation
	result := simulationDB.Where("key = ? AND version = ?", key, version).Limit(1).Find(&simulation)
	return simulation, result.Error == nil && result.RowsAffected > 0
}

func SaveCombatSimulation(simulation models.CombatSimulation) {
	if simulationDB != nil {
		simulationDB.Save(&simulation)
	}
}
