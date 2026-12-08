package service

import (
	"log/slog"

	"courtmaster-backend/app/model"
	"courtmaster-backend/app/repository"
	"courtmaster-backend/helper"

	"github.com/gofiber/fiber/v2"
	"github.com/hibiken/asynq"
)

type NotificationService struct {
	notifRepo  repository.NotificationRepository
	outboxRepo repository.OutboxRepository
	relay      *OutboxRelay
	inspector  *asynq.Inspector
	logger     *slog.Logger
}

func NewNotificationService(
	notifRepo repository.NotificationRepository,
	outboxRepo repository.OutboxRepository,
	relay *OutboxRelay,
	inspector *asynq.Inspector,
	logger *slog.Logger,
) *NotificationService {
	return &NotificationService{
		notifRepo:  notifRepo,
		outboxRepo: outboxRepo,
		relay:      relay,
		inspector:  inspector,
		logger:     logger,
	}
}

// ListNotifications godoc
//
// @Summary Ambil daftar notifikasi milik pengguna yang sedang login
// @Description Mengambil riwayat notifikasi yang telah dikirim secara asinkron oleh worker Asynq untuk pengguna aktif.
// @Security BearerAuth
// @Tags Notifications
// @Produce json
// @Success 200 {object} model.WebResponse{data=[]model.Notification}
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Router /notifications [get]
// @Router /notifications/mine [get]
func (s *NotificationService) ListNotifications(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	user, ok := helper.CurrentUser(c)
	if !ok {
		return helper.Unauthorized("belum terautentikasi")
	}

	list, err := s.notifRepo.FindByUserID(ctx, user.ID)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "daftar notifikasi berhasil diambil", list)
}

// RetryOutbox godoc
//
// @Summary Trigger manual relay event outbox yang tertunda (Admin Only)
// @Description Memicu OutboxRelay untuk mengirim ulang event yang belum terpublikasi ke antrean Redis Asynq dengan TaskID idempoten. Membutuhkan permission outbox:manage.
// @Security BearerAuth
// @Tags Notifications
// @Produce json
// @Success 200 {object} model.WebResponse{data=model.OutboxRetryResponse}
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Failure 403 {object} model.ErrorResponse "Tidak memiliki permission outbox:manage"
// @Router /notifications/outbox/retry [post]
func (s *NotificationService) RetryOutbox(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	count, err := s.relay.PublishPending(ctx)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "relay outbox berhasil dijalankan", model.OutboxRetryResponse{Published: count})
}

// GetQueueStats godoc
//
// @Summary Monitoring statistik antrean Asynq dan outbox event (Admin Only)
// @Description Menampilkan jumlah event outbox tertunda di PostgreSQL dan statistik antrean Asynq di Redis. Tetap mengembalikan 200 secara parsial jika Redis sedang tidak dapat dihubungi. Membutuhkan permission queue:monitor.
// @Security BearerAuth
// @Tags Admin
// @Produce json
// @Success 200 {object} model.WebResponse{data=model.QueueStatsResponse}
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Failure 403 {object} model.ErrorResponse "Tidak memiliki permission queue:monitor"
// @Router /admin/queue [get]
func (s *NotificationService) GetQueueStats(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	pendingOutbox, err := s.outboxRepo.CountPending(ctx)
	if err != nil {
		return helper.Internal(err)
	}

	queueInfo, err := s.inspector.GetQueueInfo("default")
	if err != nil {
		// Redis sempat tidak tersedia: tetap kembalikan statistik outbox SQL.
		s.logger.Warn("gagal_mengambil_info_antrean_redis", slog.String("error", err.Error()))
		return helper.Success(c, fiber.StatusOK, "statistik antrean parsial", model.QueueStatsResponse{
			PendingOutbox: pendingOutbox,
			AsynqQueue:    nil,
		})
	}

	return helper.Success(c, fiber.StatusOK, "statistik antrean berhasil diambil", model.QueueStatsResponse{
		PendingOutbox: pendingOutbox,
		AsynqQueue: &model.AsynqQueueInfo{
			Active:    queueInfo.Active,
			Pending:   queueInfo.Pending,
			Scheduled: queueInfo.Scheduled,
			Retry:     queueInfo.Retry,
			Archived:  queueInfo.Archived,
			Completed: queueInfo.Completed,
			Size:      queueInfo.Size,
		},
	})
}
