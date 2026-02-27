package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"decode/internal/app/ds"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus" // ДОБАВИЛИ ИМПОРТ
)

// ================ ДОМЕН: ЗАЯВКИ (8 методов) ================

// GetUserFlightServs godoc
// @Summary Получить заявки пользователя
// @Description Возвращает список заявок текущего аутентифицированного пользователя (фильтрует "удален" и "черновик")
// @Tags flight-servs
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param status query string false "Фильтр по статусу"
// @Param date_from query string false "Дата от (формат: YYYY-MM-DD)"
// @Param date_to query string false "Дата до (формат: YYYY-MM-DD)"
// @Success 200 {object} map[string]interface{}
// @Failure 401 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /flight-servs [get]
func (h *Handler) GetUserFlightServs(ctx *gin.Context) {
	statusFilter := ctx.Query("status")
	dateFrom := ctx.Query("date_from")
	dateTo := ctx.Query("date_to")

	// Получаем ID текущего пользователя
	userID, exists := ctx.Get("user_id")
	if !exists {
		h.errorResponse(ctx, http.StatusUnauthorized, fmt.Errorf("user not authenticated"))
		return
	}

	// Получаем ВСЕ заявки (потом отфильтруем по пользователю)
	requests, err := h.Repository.GetAllRequests()
	if err != nil {
		h.errorResponse(ctx, http.StatusInternalServerError, err)
		return
	}

	var filteredRequests []ds.FlightServ
	for _, req := range requests {
		// Фильтр 1: только заявки текущего пользователя
		if req.UserID != userID.(uint) {
			continue
		}

		// Фильтр 2: скрываем удаленные и черновики (кроме специальных случаев)
		if req.Status == "удален" {
			continue
		}

		// Фильтр 3: по статусу
		if statusFilter != "" && statusFilter != "все" && req.Status != statusFilter {
			continue
		}

		// Фильтр 4: по дате
		if dateFrom != "" {
			if date, err := time.Parse("2006-01-02", dateFrom); err == nil {
				if req.DateCreate.Before(date) {
					continue
				}
			}
		}
		if dateTo != "" {
			if date, err := time.Parse("2006-01-02", dateTo); err == nil {
				if req.DateCreate.After(date) {
					continue
				}
			}
		}

		filteredRequests = append(filteredRequests, req)
	}

	// Добавляем информацию о количестве позиций
	for i := range filteredRequests {
		requestWithItems, err := h.Repository.GetRequestWithItems(filteredRequests[i].ID)
		if err == nil {
			count := 0
			for _, item := range requestWithItems.Subjservs {
				if strings.TrimSpace(item.Price) != "" && item.Price != "0" {
					count++
				}
			}
			filteredRequests[i].TotalPrice = fmt.Sprintf("%s (items: %d)",
				filteredRequests[i].TotalPrice, count)
		}
	}

	ctx.JSON(http.StatusOK, gin.H{
		"requests": filteredRequests,
		"count":    len(filteredRequests),
		"filters": gin.H{
			"status":    statusFilter,
			"date_from": dateFrom,
			"date_to":   dateTo,
		},
	})
}

// ================ ОБНОВЛЁННЫЙ МЕТОД ДЛЯ 8-Й ЛАБОРАТОРНОЙ ================
// GetAllFlightServs godoc
// @Summary Получить все заявки (для модератора)
// @Description Возвращает список всех заявок с количеством выполненных подуслуг
// @Tags flight-servs
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param status query string false "Фильтр по статусу"
// @Param date_from query string false "Дата от (формат: YYYY-MM-DD)"
// @Param date_to query string false "Дата до (формат: YYYY-MM-DD)"
// @Success 200 {object} map[string]interface{}
// @Failure 401 {object} map[string]interface{}
// @Failure 403 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /moderator/flight-servs [get]
func (h *Handler) GetAllFlightServs(ctx *gin.Context) {
	// Получаем параметры фильтрации из запроса
	statusFilter := ctx.Query("status")
	dateFrom := ctx.Query("date_from")
	dateTo := ctx.Query("date_to")

	logrus.Printf("📋 Moderator getting all flight servs: status=%s, from=%s, to=%s",
		statusFilter, dateFrom, dateTo)

	// Используем новый метод репозитория с фильтрацией
	requests, err := h.Repository.GetFlightServsForModerator(statusFilter, dateFrom, dateTo)
	if err != nil {
		logrus.Printf("❌ Failed to get flight servs: %v", err)
		h.errorResponse(ctx, http.StatusInternalServerError, err)
		return
	}

	// Формируем ответ с дополнительной информацией о прогрессе
	var response []gin.H
	for _, req := range requests {
		// Получаем количество выполненных подуслуг (где Result не пустой)
		completedCount, _ := h.Repository.GetCompletedSubjservsCount(req.ID)

		// Общее количество подуслуг в заявке
		totalCount := int64(len(req.Subjservs))

		// Считаем процент выполнения
		progressPercent := 0
		if totalCount > 0 {
			progressPercent = int(completedCount * 100 / totalCount)
		}

		// Определяем статус для отображения
		displayStatus := req.Status
		if req.Status == "processing" {
			displayStatus = "в обработке"
		}

		response = append(response, gin.H{
			"id":               req.ID,
			"status":           req.Status,
			"display_status":   displayStatus,
			"total_price":      req.TotalPrice,
			"date_create":      req.DateCreate,
			"date_update":      req.DateUpdate,
			"date_finish":      req.DateFinish,
			"user_login":       req.User.Login,
			"user_id":          req.UserID,
			"subtasks_total":   totalCount,
			"subtasks_done":    completedCount,
			"progress":         fmt.Sprintf("%d/%d", completedCount, totalCount),
			"progress_percent": progressPercent,
			"has_results":      completedCount > 0,
		})
	}

	logrus.Printf("✅ Returning %d flight servs for moderator", len(response))

	ctx.JSON(http.StatusOK, gin.H{
		"requests": response,
		"count":    len(response),
		"filters": gin.H{
			"status":    statusFilter,
			"date_from": dateFrom,
			"date_to":   dateTo,
		},
	})
}

// GetFlightServ godoc
// @Summary Получить детали заявки
// @Description Возвращает детальную информацию о конкретной заявке
// @Tags flight-servs
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID заявки"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 404 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /flight-servs/{id} [get]
func (h *Handler) GetFlightServ(ctx *gin.Context) {
	idStr := ctx.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		h.errorResponse(ctx, http.StatusBadRequest, err)
		return
	}

	request, err := h.Repository.GetRequestWithItems(uint(id))
	if err != nil {
		h.errorResponse(ctx, http.StatusNotFound, fmt.Errorf("request not found"))
		return
	}

	user, err := h.Repository.GetUserByID(request.UserID)
	if err != nil {
		h.errorResponse(ctx, http.StatusInternalServerError, err)
		return
	}

	var itemsWithImages []gin.H
	for _, item := range request.Subjservs {
		itemsWithImages = append(itemsWithImages, gin.H{
			"id":       item.ID,
			"service":  item.Service,
			"quantity": item.Quantity,
			"price":    item.Price,
			"result":   item.Result, // ДОБАВИЛИ поле result для отображения в деталях
			"image_url": func() string {
				if item.Service.Img != "" {
					return "/uploads/" + item.Service.Img
				}
				return ""
			}(),
		})
	}

	ctx.JSON(http.StatusOK, gin.H{
		"request": gin.H{
			"id":          request.ID,
			"status":      request.Status,
			"total_price": request.TotalPrice,
			"date_create": request.DateCreate,
			"date_update": request.DateUpdate,
			"date_finish": request.DateFinish,
			"user_login":  user.Login,
			"items":       itemsWithImages,
		},
	})
}

// UpdateFlightServ godoc
// @Summary Обновить заявку
// @Description Обновляет данные существующей заявки
// @Tags flight-servs
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID заявки"
// @Param updates body map[string]interface{} true "Обновляемые поля"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 401 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /flight-servs/{id} [put]
func (h *Handler) UpdateFlightServ(ctx *gin.Context) {
	idStr := ctx.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		h.errorResponse(ctx, http.StatusBadRequest, err)
		return
	}

	var updates map[string]interface{}
	if err := ctx.BindJSON(&updates); err != nil {
		h.errorResponse(ctx, http.StatusBadRequest, err)
		return
	}

	delete(updates, "id")
	delete(updates, "status")
	delete(updates, "user_id")
	delete(updates, "date_create")
	delete(updates, "date_finish")

	if err := h.Repository.UpdateRequest(uint(id), updates); err != nil {
		h.errorResponse(ctx, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Request updated",
	})
}

// SubmitFlightServ godoc
// @Summary Отправить заявку на обработку
// @Description Отправляет черновик заявки на обработку (меняет статус на 'формирование')
// @Tags flight-servs
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID заявки"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 401 {object} map[string]interface{}
// @Failure 404 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /flight-servs/{id}/submit [put]
func (h *Handler) SubmitFlightServ(ctx *gin.Context) {
	idStr := ctx.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		h.errorResponse(ctx, http.StatusBadRequest, err)
		return
	}

	request, err := h.Repository.GetRequestWithItems(uint(id))
	if err != nil {
		h.errorResponse(ctx, http.StatusNotFound, fmt.Errorf("request not found"))
		return
	}

	if request.Status != "черновик" {
		h.errorResponse(ctx, http.StatusBadRequest,
			fmt.Errorf("only draft requests can be submitted"))
		return
	}

	if len(request.Subjservs) == 0 {
		h.errorResponse(ctx, http.StatusBadRequest,
			fmt.Errorf("request must have at least one service"))
		return
	}

	if err := h.Repository.UpdateRequestStatus(uint(id), "формирование"); err != nil {
		h.errorResponse(ctx, http.StatusInternalServerError, err)
		return
	}

	if err := h.Repository.UpdateRequest(uint(id), map[string]interface{}{
		"date_update": time.Now(),
	}); err != nil {
		h.errorResponse(ctx, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":    "Request submitted",
		"new_status": "формирование",
	})
}

// CompleteFlightServ godoc
// @Summary Завершить заявку (запускает асинхронную обработку)
// @Description Запускает асинхронный Python-сервис для обработки подуслуг
// @Tags flight-servs
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID заявки"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 401 {object} map[string]interface{}
// @Failure 403 {object} map[string]interface{}
// @Failure 404 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /moderator/flight-servs/{id}/complete [put]
func (h *Handler) CompleteFlightServ(ctx *gin.Context) {
	// 1. ПОЛУЧАЕМ ID ИЗ URL
	idStr := ctx.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		h.errorResponse(ctx, http.StatusBadRequest, err)
		return
	}

	// 2. ПОЛУЧАЕМ ЗАЯВКУ СО ВСЕМИ ДЕТАЛЯМИ (используем новый метод!)
	flightServ, err := h.Repository.GetFlightServWithDetails(uint(id))
	if err != nil {
		logrus.Printf("❌ Failed to get flight serv %d: %v", id, err)
		h.errorResponse(ctx, http.StatusInternalServerError, err)
		return
	}
	if flightServ == nil {
		h.errorResponse(ctx, http.StatusNotFound, fmt.Errorf("request not found"))
		return
	}

	// 3. ПРОВЕРЯЕМ СТАТУС - только "формирование" можно отправлять в обработку
	if flightServ.Status != "формирование" {
		h.errorResponse(ctx, http.StatusBadRequest,
			fmt.Errorf("only requests in 'формирование' can be processed, current status: %s", flightServ.Status))
		return
	}

	// 4. ПРОВЕРЯЕМ, ЕСТЬ ЛИ ПОДУСЛУГИ ДЛЯ ОБРАБОТКИ
	if len(flightServ.Subjservs) == 0 {
		// Если подуслуг нет, сразу завершаем
		if err := h.Repository.UpdateFlightServStatus(uint(id), "завершено"); err != nil {
			h.errorResponse(ctx, http.StatusInternalServerError, err)
			return
		}

		logrus.Printf("✅ Flight %d completed (no subtasks)", id)
		ctx.JSON(http.StatusOK, gin.H{
			"message":        "Request completed (no subtasks)",
			"flight_id":      id,
			"status":         "завершено",
			"subtasks_total": 0,
		})
		return
	}

	// 5. МЕНЯЕМ СТАТУС НА "processing" (в обработке)
	if err := h.Repository.UpdateFlightServStatus(uint(id), "processing"); err != nil {
		logrus.Printf("❌ Failed to update flight %d status: %v", id, err)
		h.errorResponse(ctx, http.StatusInternalServerError, err)
		return
	}
	logrus.Printf("🔄 Flight %d status changed to: processing", id)

	// 6. ЗАПУСКАЕМ АСИНХРОННЫЙ СЕРВИС В ГОРУТИНЕ (НЕ БЛОКИРУЕМ ОТВЕТ!)
	go h.callAsyncService(flightServ)

	// 7. СРАЗУ ОТВЕЧАЕМ КЛИЕНТУ (НЕ ЖДЁМ ОБРАБОТКИ)
	ctx.JSON(http.StatusOK, gin.H{
		"message":        "Async processing started",
		"flight_id":      id,
		"status":         "processing",
		"subtasks_total": len(flightServ.Subjservs),
	})
}

// callAsyncService вызывает Python-сервис (вспомогательный метод)
func (h *Handler) callAsyncService(flightServ *ds.FlightServ) {
	logrus.Printf("🚀 Starting async processing for flight %d with %d subtasks",
		flightServ.ID, len(flightServ.Subjservs))

	// Формируем данные для отправки в Python-сервис
	type ServiceData struct {
		ID       uint   `json:"id"`
		Name     string `json:"name"`
		Quantity int    `json:"quantity"`
		Price    string `json:"price"`
	}

	data := struct {
		FlightID uint          `json:"flight_id"`
		Services []ServiceData `json:"services"`
	}{
		FlightID: flightServ.ID,
		Services: make([]ServiceData, 0, len(flightServ.Subjservs)),
	}

	// Заполняем данные о всех подуслугах
	for _, subj := range flightServ.Subjservs {
		data.Services = append(data.Services, ServiceData{
			ID:       subj.ID,
			Name:     subj.Service.Name,
			Quantity: subj.Quantity,
			Price:    subj.Price,
		})
		logrus.Printf("  - Subjserv %d: %s x%d", subj.ID, subj.Service.Name, subj.Quantity)
	}

	// Отправляем в Python-сервис (асинхронно)
	// TODO: Раскомментировать, когда Python-сервис будет готов

	jsonData, err := json.Marshal(data)
	if err != nil {
		logrus.Errorf("❌ Failed to marshal data for flight %d: %v", flightServ.ID, err)
		return
	}

	// URL Python-сервиса (по умолчанию localhost:8000)
	pythonServiceURL := fmt.Sprintf("http://localhost:8000/api/process/%d", flightServ.ID)

	// Создаем HTTP-клиент с таймаутом
	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	// Отправляем POST-запрос
	resp, err := client.Post(pythonServiceURL, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		logrus.Errorf("❌ Failed to call Python service for flight %d: %v", flightServ.ID, err)
		return
	}
	defer resp.Body.Close()

	logrus.Printf("📤 Python service responded with status: %d", resp.StatusCode)

	if resp.StatusCode == http.StatusOK {
		logrus.Printf("✅ Async processing started successfully for flight %d", flightServ.ID)
	} else {
		logrus.Printf("⚠️ Python service returned non-200 status: %d", resp.StatusCode)
	}

	// ВРЕМЕННО: логируем, что отправили бы
	logrus.Printf("📤 Would send to Python service: %+v", data)
}

// DeleteFlightServ godoc
// @Summary Удалить заявку
// @Description Помечает заявку как удаленную (меняет статус на 'удален')
// @Tags flight-servs
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID заявки"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 401 {object} map[string]interface{}
// @Failure 404 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /flight-servs/{id} [delete]
func (h *Handler) DeleteFlightServ(ctx *gin.Context) {
	idStr := ctx.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		h.errorResponse(ctx, http.StatusBadRequest, err)
		return
	}

	if err := h.Repository.UpdateRequestStatus(uint(id), "удален"); err != nil {
		h.errorResponse(ctx, http.StatusInternalServerError, err)
		return
	}

	if err := h.Repository.UpdateRequest(uint(id), map[string]interface{}{
		"date_update": time.Now(),
	}); err != nil {
		h.errorResponse(ctx, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":    "Request deleted",
		"new_status": "удален",
	})
}
