package repository

import (
	"decode/internal/app/ds"
	"fmt"
	"time"

	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// GetOrCreateCartFlightServ получает или создает корзину-заявку
func (r *Repository) GetOrCreateCartFlightServ(userID uint) (uint, error) {
	var flightServ ds.FlightServ

	err := r.db.Where("user_id = ? AND status = ?", userID, "черновик").First(&flightServ).Error
	if err == gorm.ErrRecordNotFound {
		flightServ = ds.FlightServ{
			UserID:     userID,
			Status:     "черновик",
			TotalPrice: "0",
			DateCreate: time.Now(),
			DateUpdate: time.Now(),
		}
		err = r.db.Create(&flightServ).Error
		if err != nil {
			return 0, fmt.Errorf("ошибка создания корзины: %w", err)
		}
		logrus.Printf("✅ Создана новая корзина-заявка, ID=%d", flightServ.ID)
	} else if err != nil {
		return 0, fmt.Errorf("ошибка поиска корзины: %w", err)
	}

	return flightServ.ID, nil
}

// GetCartItemsCount аналог GetMiniplaneItemsCount
func (r *Repository) GetCartItemsCount() int64 {
	var count int64
	userID := uint(1) // временно

	flightServID, err := r.GetOrCreateCartFlightServ(userID)
	if err != nil {
		return 0
	}

	r.db.Model(&ds.Subjserv{}).Where("flight_serv_id = ?", flightServID).Count(&count)
	return count
}

// GetFlightServByID - получить заявку по ID
func (r *Repository) GetFlightServByID(id uint) (ds.FlightServ, error) {
	var flightServ ds.FlightServ
	err := r.db.Preload("User").First(&flightServ, id).Error
	return flightServ, err
}

// ================ НОВЫЕ МЕТОДЫ ДЛЯ 8-Й ЛАБОРАТОРНОЙ ================

// GetFlightServWithDetails получает заявку со всеми подуслугами и сервисами
// Используется в CompleteFlightServ для отправки данных в Python-сервис
func (r *Repository) GetFlightServWithDetails(id uint) (*ds.FlightServ, error) {
	var flightServ ds.FlightServ

	logrus.Printf("🔍 Getting flight serv %d with details", id)

	// Preload загружает связанные данные:
	// - User - кто создал заявку
	// - Subjservs - все подуслуги в заявке
	// - Subjservs.Service - детали каждой услуги
	err := r.db.
		Preload("User").
		Preload("Subjservs").
		Preload("Subjservs.Service").
		Where("id = ?", id).
		First(&flightServ).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			logrus.Printf("❌ Flight serv %d not found", id)
			return nil, nil
		}
		logrus.Printf("❌ Failed to get flight serv %d with details: %v", id, err)
		return nil, err
	}

	logrus.Printf("✅ Found flight serv %d with %d subjservs", id, len(flightServ.Subjservs))
	return &flightServ, nil
}

// GetFlightServsForModerator получает все заявки для модератора с фильтрацией
// Используется в GetAllFlightServs для отображения списка с прогрессом
func (r *Repository) GetFlightServsForModerator(status, dateFrom, dateTo string) ([]ds.FlightServ, error) {
	var requests []ds.FlightServ

	logrus.Printf("🔍 Getting flight servs for moderator: status=%s, from=%s, to=%s",
		status, dateFrom, dateTo)

	// Базовый запрос с предзагрузкой пользователя и подуслуг
	query := r.db.
		Preload("User").
		Preload("Subjservs")

	// Фильтр по статусу (если указан и не "все")
	if status != "" && status != "все" {
		query = query.Where("status = ?", status)
	}

	// Фильтр по дате от (начало дня)
	if dateFrom != "" {
		query = query.Where("date_create >= ?", dateFrom+" 00:00:00")
	}

	// Фильтр по дате до (конец дня)
	if dateTo != "" {
		query = query.Where("date_create <= ?", dateTo+" 23:59:59")
	}

	// Сортировка: сначала новые
	err := query.Order("date_create DESC").Find(&requests).Error
	if err != nil {
		logrus.Printf("❌ Failed to get flight servs for moderator: %v", err)
		return nil, err
	}

	logrus.Printf("✅ Found %d flight servs for moderator", len(requests))
	return requests, nil
}

// UpdateFlightServStatus обновляет статус заявки
// Используется в CompleteFlightServ для смены статуса на "processing"
func (r *Repository) UpdateFlightServStatus(id uint, status string) error {
	logrus.Printf("🔄 Updating flight serv %d status to: %s", id, status)

	result := r.db.Model(&ds.FlightServ{}).
		Where("id = ?", id).
		Update("status", status)

	if result.Error != nil {
		logrus.Printf("❌ Failed to update flight serv %d status: %v", id, result.Error)
		return result.Error
	}

	if result.RowsAffected == 0 {
		logrus.Printf("⚠️ Flight serv %d not found", id)
		return fmt.Errorf("flight serv %d not found", id)
	}

	logrus.Printf("✅ Flight serv %d status updated to: %s", id, status)
	return nil
}
