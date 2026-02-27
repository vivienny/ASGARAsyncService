package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// AsyncResultsRequest структура для приёма результатов от Python-сервиса
type AsyncResultsRequest struct {
	FlightID uint          `json:"flight_id"`
	Results  []AsyncResult `json:"results"`
}

type AsyncResult struct {
	SubjservID uint   `json:"subjserv_id"`
	Result     string `json:"result"` // Результат обработки (например, "одобрено", сумма и т.д.)
}

// SaveAsyncResults godoc
// @Summary Принять результаты асинхронной обработки
// @Description Эндпоинт для Python-сервиса (с проверкой секретного ключа 8 байт)
// @Tags moderator
// @Accept json
// @Produce json
// @Param id path int true "FlightServ ID"
// @Param request body AsyncResultsRequest true "Результаты обработки"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 403 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /moderator/flight-servs/{id}/results [post]
func (h *Handler) SaveAsyncResults(ctx *gin.Context) {
	// 1. ПРОВЕРКА СЕКРЕТНОГО КЛЮЧА (8 байт = 8 символов как в методичке)
	secret := ctx.GetHeader("X-Async-Secret")
	if secret != "asgar2025" { // Константа 8 символов
		logrus.Warnf("❌ Invalid secret key attempt: %s", secret)
		ctx.JSON(http.StatusForbidden, gin.H{"error": "invalid secret"})
		return
	}

	// 2. ПОЛУЧАЕМ ID ЗАЯВКИ ИЗ URL
	flightID, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		logrus.Printf("❌ Invalid flight ID: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid flight id"})
		return
	}

	// 3. ПАРСИМ ТЕЛО ЗАПРОСА
	var req AsyncResultsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		logrus.Printf("❌ Failed to parse request body: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	logrus.Printf("📥 Received async results for flight %d: %d results", flightID, len(req.Results))

	// 4. СОХРАНЯЕМ РЕЗУЛЬТАТЫ ДЛЯ КАЖДОЙ ПОДУСЛУГИ
	successCount := 0
	for _, res := range req.Results {
		logrus.Printf("  - Updating subjserv %d with result: %s", res.SubjservID, res.Result)

		if err := h.Repository.UpdateSubjservResult(res.SubjservID, res.Result); err != nil {
			logrus.Errorf("❌ Failed to update subjserv %d: %v", res.SubjservID, err)
		} else {
			successCount++
			logrus.Printf("  ✅ Subjserv %d updated successfully", res.SubjservID)
		}
	}

	// 5. ПРОВЕРЯЕМ, ВСЕ ЛИ ПОДУСЛУГИ ОБРАБОТАНЫ
	flightServ, err := h.Repository.GetFlightServWithDetails(uint(flightID))
	if err != nil {
		logrus.Errorf("❌ Failed to get flight serv details: %v", err)
	} else if flightServ != nil {
		// Считаем, сколько подуслуг уже имеют результат
		completedCount := 0
		for _, subj := range flightServ.Subjservs {
			if subj.Result != "" {
				completedCount++
			}
		}

		logrus.Printf("📊 Flight %d progress: %d/%d subtasks completed",
			flightID, completedCount, len(flightServ.Subjservs))

		// Если все подуслуги обработаны, меняем статус заявки на "завершено"
		if completedCount == len(flightServ.Subjservs) && len(flightServ.Subjservs) > 0 {
			if err := h.Repository.UpdateFlightServStatus(uint(flightID), "завершено"); err != nil {
				logrus.Errorf("❌ Failed to update flight status: %v", err)
			} else {
				logrus.Printf("✅ Flight %d fully completed!", flightID)
			}
		}
	}

	// 6. ОТВЕЧАЕМ PYTHON-СЕРВИСУ
	ctx.JSON(http.StatusOK, gin.H{
		"status":    "results saved",
		"received":  len(req.Results),
		"saved":     successCount,
		"flight_id": flightID,
	})
}
