package service

import (
	"errors"
	"log/slog"

	"courtmaster-backend/app/model"
	"courtmaster-backend/app/repository"
	"courtmaster-backend/helper"

	"github.com/gofiber/fiber/v2"
)

type CourtService struct {
	repo   repository.CourtRepository
	logger *slog.Logger
}

func NewCourtService(repo repository.CourtRepository, logger *slog.Logger) *CourtService {
	return &CourtService{repo: repo, logger: logger}
}

// ListCourts godoc
//
// @Summary Daftar seluruh gelanggang olahraga
// @Description Mengambil daftar gelanggang aktif. Dapat difilter dengan query sport_type (padel, badminton, futsal, basketball).
// @Tags Courts
// @Produce json
// @Param sport_type query string false "Filter jenis olahraga (padel, badminton, futsal, basketball)"
// @Success 200 {object} model.WebResponse{data=[]model.Court}
// @Failure 500 {object} model.ErrorResponse "Kesalahan internal server"
// @Router /courts [get]
func (s *CourtService) ListCourts(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	sportType := c.Query("sport_type")
	courts, err := s.repo.FindAll(ctx, sportType)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "daftar lapangan berhasil diambil", courts)
}

// GetCourtByID godoc
//
// @Summary Ambil detail lapangan berdasarkan ID
// @Description Mengambil detail master gelanggang olahraga berdasarkan ID.
// @Tags Courts
// @Produce json
// @Param id path int true "Court ID"
// @Success 200 {object} model.WebResponse{data=model.Court}
// @Failure 400 {object} model.ErrorResponse "ID lapangan tidak valid"
// @Failure 404 {object} model.ErrorResponse "Lapangan tidak ditemukan"
// @Router /courts/{id} [get]
func (s *CourtService) GetCourtByID(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.BadRequest("ID lapangan tidak valid")
	}

	court, err := s.repo.FindByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return helper.NotFound("lapangan tidak ditemukan")
	} else if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "detail lapangan berhasil diambil", court)
}

// ListSlots godoc
//
// @Summary Ambil jadwal slot jam ketersediaan lapangan
// @Description Mengambil daftar slot jam operasional gelanggang pada tanggal tertentu (format YYYY-MM-DD).
// @Tags Courts
// @Produce json
// @Param id path int true "Court ID"
// @Param date query string true "Tanggal format YYYY-MM-DD"
// @Success 200 {object} model.WebResponse{data=[]model.CourtSlot}
// @Failure 400 {object} model.ErrorResponse "ID lapangan tidak valid atau parameter date wajib diisi"
// @Router /courts/{id}/slots [get]
func (s *CourtService) ListSlots(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.BadRequest("ID lapangan tidak valid")
	}
	date := c.Query("date")
	if date == "" {
		return helper.BadRequest("parameter date wajib diisi (YYYY-MM-DD)")
	}

	slots, err := s.repo.FindSlotsByCourtAndDate(ctx, id, date)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "jadwal slot lapangan berhasil diambil", slots)
}

// CreateCourt godoc
//
// @Summary Tambah gelanggang baru (Admin/Manager)
// @Description Menambahkan master gelanggang baru. Membutuhkan permission court:create.
// @Security BearerAuth
// @Tags Courts
// @Accept json
// @Produce json
// @Param request body model.CreateCourtRequest true "Data Lapangan"
// @Success 201 {object} model.WebResponse{data=model.Court}
// @Failure 400 {object} model.ErrorResponse "Body JSON tidak valid atau aturan bisnis tidak terpenuhi"
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Failure 403 {object} model.ErrorResponse "Tidak memiliki permission court:create"
// @Failure 422 {object} model.ErrorResponse "Validasi input gagal"
// @Router /courts [post]
func (s *CourtService) CreateCourt(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	var req model.CreateCourtRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("format body JSON tidak valid")
	}
	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}
	if err := ValidateCourtCreation(req.Name, req.SportType, req.HourlyRate); err != nil {
		return helper.BadRequest(err.Error())
	}

	court := model.Court{
		Name:       req.Name,
		SportType:  req.SportType,
		HourlyRate: req.HourlyRate,
	}
	if err := s.repo.Create(ctx, &court); err != nil {
		return helper.Internal(err)
	}
	return helper.Created(c, "lapangan berhasil ditambahkan", court, "")
}

// UpdateHourlyRate godoc
//
// @Summary Update tarif per jam dengan Optimistic Locking
// @Description Memperbarui tarif per jam gelanggang menggunakan kolom version (Optimistic Locking) untuk mencegah lost updates. Membutuhkan permission court:manage.
// @Security BearerAuth
// @Tags Courts
// @Accept json
// @Produce json
// @Param id path int true "Court ID"
// @Param request body model.UpdateHourlyRateRequest true "Update Tarif"
// @Success 200 {object} model.WebResponse
// @Failure 400 {object} model.ErrorResponse "ID atau body JSON tidak valid"
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Failure 403 {object} model.ErrorResponse "Tidak memiliki permission court:manage"
// @Failure 404 {object} model.ErrorResponse "Lapangan tidak ditemukan"
// @Failure 409 {object} model.ErrorResponse "Konflik versi (Optimistic Locking): data telah diubah pengguna lain"
// @Failure 422 {object} model.ErrorResponse "Validasi input gagal"
// @Router /courts/{id}/rate [patch]
// @Router /courts/{id} [patch]
func (s *CourtService) UpdateHourlyRate(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.BadRequest("ID lapangan tidak valid")
	}
	var req model.UpdateHourlyRateRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("format body JSON tidak valid")
	}
	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}
	if req.HourlyRate > 2_000_000 {
		return helper.BadRequest(ErrMaxRateExceeded.Error())
	}

	if _, err := s.repo.FindByID(ctx, id); errors.Is(err, repository.ErrNotFound) {
		return helper.NotFound("lapangan tidak ditemukan")
	} else if err != nil {
		return helper.Internal(err)
	}

	err := s.repo.UpdateHourlyRateOptimistic(ctx, id, req.HourlyRate, req.Version)
	if errors.Is(err, repository.ErrConflict) {
		return helper.Conflict("gagal update tarif: data lapangan telah dimodifikasi oleh pengguna lain, silakan refresh")
	} else if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "tarif lapangan berhasil diupdate", nil)
}
