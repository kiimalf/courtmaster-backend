package service

import (
	"errors"
	"log/slog"
	"time"

	"courtmaster-backend/app/model"
	"courtmaster-backend/app/repository"
	"courtmaster-backend/helper"

	"github.com/gofiber/fiber/v2"
)

type ReviewService struct {
	repo        repository.ReviewRepository
	bookingRepo repository.BookingRepository
	perms       *helper.PermissionSet
	logger      *slog.Logger
}

func NewReviewService(
	repo repository.ReviewRepository,
	bookingRepo repository.BookingRepository,
	perms *helper.PermissionSet,
	logger *slog.Logger,
) *ReviewService {
	return &ReviewService{repo: repo, bookingRepo: bookingRepo, perms: perms, logger: logger}
}

// CreateReview godoc
//
// @Summary Beri ulasan dan rating pada lapangan (Wajib ada riwayat sewa di SQL)
// @Description Menyimpan ulasan gelanggang ke MongoDB setelah memverifikasi riwayat booking pengguna di PostgreSQL. Membutuhkan permission review:create.
// @Security BearerAuth
// @Tags Reviews
// @Accept json
// @Produce json
// @Param id path int true "Court ID"
// @Param request body model.CreateReviewRequest true "Data Review"
// @Success 201 {object} model.WebResponse{data=model.CourtReview}
// @Failure 400 {object} model.ErrorResponse "ID lapangan atau body JSON tidak valid, atau memuat kata terlarang"
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Failure 403 {object} model.ErrorResponse "Tidak memiliki permission review:create atau belum pernah menyewa gelanggang ini"
// @Failure 409 {object} model.ErrorResponse "Pengguna sudah memberikan ulasan untuk gelanggang ini"
// @Failure 422 {object} model.ErrorResponse "Validasi input gagal"
// @Router /courts/{id}/reviews [post]
func (s *ReviewService) CreateReview(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	user, ok := helper.CurrentUser(c)
	if !ok {
		return helper.Unauthorized("belum terautentikasi")
	}

	courtID, ok := helper.ParamID(c)
	if !ok {
		return helper.BadRequest("ID lapangan tidak valid")
	}

	var req model.CreateReviewRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("body bukan JSON valid")
	}
	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}
	if err := ValidateReviewInput(req.Rating, req.Comment); err != nil {
		return helper.BadRequest(err.Error())
	}

	// Verifikasi riwayat sewa di SQL sesuai SOP Bagian 3 & Modul 10
	if s.bookingRepo != nil {
		hasBooked, err := s.bookingRepo.HasUserBookedCourt(ctx, user.ID, courtID)
		if err != nil {
			return helper.Internal(err)
		}
		if !hasBooked {
			return helper.Forbidden("anda hanya dapat memberikan ulasan pada gelanggang yang pernah anda sewa")
		}
	}

	rev := model.CourtReview{
		CourtID:  courtID,
		UserID:   user.ID,
		UserName: user.FullName,
		Rating:   req.Rating,
		Comment:  req.Comment,
		Tags:     req.Tags,
	}

	if err := s.repo.Create(ctx, &rev); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return helper.Conflict("anda sudah memberikan ulasan untuk gelanggang ini")
		}
		return helper.Internal(err)
	}

	return helper.Created(c, "ulasan berhasil ditambahkan", rev, "")
}

// ListReviews godoc
//
// @Summary Ambil daftar ulasan gelanggang
// @Description Mengambil seluruh ulasan gelanggang dari MongoDB diurutkan dari yang terbaru.
// @Tags Reviews
// @Produce json
// @Param id path int true "Court ID"
// @Success 200 {object} model.WebResponse{data=[]model.CourtReview}
// @Failure 400 {object} model.ErrorResponse "ID lapangan tidak valid"
// @Router /courts/{id}/reviews [get]
func (s *ReviewService) ListReviews(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	courtID, ok := helper.ParamID(c)
	if !ok {
		return helper.BadRequest("ID lapangan tidak valid")
	}

	reviews, err := s.repo.FindByCourtID(ctx, courtID)
	if err != nil {
		return helper.Internal(err)
	}

	return helper.Success(c, fiber.StatusOK, "daftar ulasan berhasil diambil", reviews)
}

// GetCourtSummary godoc
//
// @Summary Ringkasan agregasi rating, distribusi bintang, & top tags gelanggang
// @Description Menghitung rata-rata rating, total ulasan, distribusi rating bintang 1-5, dan 5 tag terpopuler menggunakan Aggregation Pipeline MongoDB ($match, $facet, $unwind).
// @Tags Reviews
// @Produce json
// @Param id path int true "Court ID"
// @Success 200 {object} model.WebResponse{data=model.ReviewSummary}
// @Failure 400 {object} model.ErrorResponse "ID lapangan tidak valid"
// @Router /courts/{id}/reviews/summary [get]
func (s *ReviewService) GetCourtSummary(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	courtID, ok := helper.ParamID(c)
	if !ok {
		return helper.BadRequest("ID lapangan tidak valid")
	}

	summary, err := s.repo.GetCourtSummary(ctx, courtID)
	if err != nil {
		return helper.Internal(err)
	}

	return helper.Success(c, fiber.StatusOK, "ringkasan ulasan berhasil diambil", summary)
}

// VoteHelpful godoc
//
// @Summary Beri upvote bermanfaat pada ulasan (Anti-Self-Vote)
// @Description Menambahkan user_id ke helpful_by secara idempoten ($addToSet). Pembuat ulasan dilarang memberi vote pada ulasannya sendiri.
// @Security BearerAuth
// @Tags Reviews
// @Produce json
// @Param id path string true "Review ID"
// @Success 200 {object} model.WebResponse
// @Failure 400 {object} model.ErrorResponse "Pembuat ulasan dilarang menilai ulasannya sendiri"
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Failure 404 {object} model.ErrorResponse "Ulasan tidak ditemukan"
// @Router /reviews/{id}/helpful [post]
func (s *ReviewService) VoteHelpful(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	user, ok := helper.CurrentUser(c)
	if !ok {
		return helper.Unauthorized("belum terautentikasi")
	}
	reviewID := c.Params("reviewId")
	if reviewID == "" {
		reviewID = c.Params("id")
	}

	rev, err := s.repo.FindByID(ctx, reviewID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return helper.NotFound("ulasan tidak ditemukan")
		}
		return helper.Internal(err)
	}

	if err := ValidateHelpfulVote(rev.UserID, user.ID); err != nil {
		return helper.BadRequest(err.Error())
	}

	if err := s.repo.VoteHelpful(ctx, reviewID, user.ID); err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "vote bermanfaat berhasil dicatat", nil)
}

// VoteCourtReviewHelpful godoc
//
// @Summary Beri upvote bermanfaat pada ulasan via path gelanggang (Anti-Self-Vote)
// @Description Route alternatif di bawah /courts/{id}/reviews/{reviewId}/helpful untuk memberi upvote bermanfaat secara idempoten ($addToSet).
// @Security BearerAuth
// @Tags Reviews
// @Produce json
// @Param id path int true "Court ID"
// @Param reviewId path string true "Review ID"
// @Success 200 {object} model.WebResponse
// @Failure 400 {object} model.ErrorResponse "Pembuat ulasan dilarang menilai ulasannya sendiri"
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Failure 404 {object} model.ErrorResponse "Ulasan tidak ditemukan"
// @Router /courts/{id}/reviews/{reviewId}/helpful [post]
func (s *ReviewService) VoteCourtReviewHelpful(c *fiber.Ctx) error {
	return s.VoteHelpful(c)
}

// AddReply godoc
//
// @Summary Tambah balasan pada ulasan ($push atomik maksimal 50 balasan)
// @Description Menambahkan balasan komentar menggunakan operator $push dan $slice: -50 agar maksimal 50 balasan terbaru tersimpan.
// @Security BearerAuth
// @Tags Reviews
// @Accept json
// @Produce json
// @Param id path string true "Review ID"
// @Param request body model.AddReplyRequest true "Balasan Ulasan"
// @Success 200 {object} model.WebResponse{data=model.ReviewReply}
// @Failure 400 {object} model.ErrorResponse "Body JSON tidak valid atau memuat kata terlarang"
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Failure 404 {object} model.ErrorResponse "Ulasan tidak ditemukan"
// @Failure 422 {object} model.ErrorResponse "Validasi input gagal"
// @Router /reviews/{id}/replies [post]
func (s *ReviewService) AddReply(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	user, ok := helper.CurrentUser(c)
	if !ok {
		return helper.Unauthorized("belum terautentikasi")
	}
	reviewID := c.Params("reviewId")
	if reviewID == "" {
		reviewID = c.Params("id")
	}

	var req model.AddReplyRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("body bukan JSON valid")
	}
	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}
	if err := ValidateReplyInput(req.Comment); err != nil {
		return helper.BadRequest(err.Error())
	}

	reply := model.ReviewReply{
		UserID:    user.ID,
		UserName:  user.FullName,
		Comment:   req.Comment,
		CreatedAt: time.Now(),
	}

	if err := s.repo.AddReply(ctx, reviewID, reply); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return helper.NotFound("ulasan tidak ditemukan")
		}
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "balasan berhasil ditambahkan", reply)
}

// AddCourtReviewReply godoc
//
// @Summary Tambah balasan pada ulasan via path gelanggang ($push atomik maksimal 50 balasan)
// @Description Route alternatif di bawah /courts/{id}/reviews/{reviewId}/replies untuk menambahkan balasan komentar secara atomik.
// @Security BearerAuth
// @Tags Reviews
// @Accept json
// @Produce json
// @Param id path int true "Court ID"
// @Param reviewId path string true "Review ID"
// @Param request body model.AddReplyRequest true "Balasan Ulasan"
// @Success 200 {object} model.WebResponse{data=model.ReviewReply}
// @Failure 400 {object} model.ErrorResponse "Body JSON tidak valid atau memuat kata terlarang"
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Failure 404 {object} model.ErrorResponse "Ulasan tidak ditemukan"
// @Failure 422 {object} model.ErrorResponse "Validasi input gagal"
// @Router /courts/{id}/reviews/{reviewId}/replies [post]
func (s *ReviewService) AddCourtReviewReply(c *fiber.Ctx) error {
	return s.AddReply(c)
}

// DeleteReview godoc
//
// @Summary Hapus ulasan (Pemilik atau Moderator)
// @Description Menghapus dokumen ulasan dari MongoDB. Pemilik ulasan dapat menghapus ulasannya sendiri, sedangkan Admin/Manager dapat memoderasi dan menghapus ulasan apa pun menggunakan permission review:moderate.
// @Security BearerAuth
// @Tags Reviews
// @Produce json
// @Param id path string true "Review ID"
// @Success 204 "Ulasan berhasil dihapus; tanpa body"
// @Failure 401 {object} model.ErrorResponse "Belum terautentikasi"
// @Failure 403 {object} model.ErrorResponse "Bukan pemilik ulasan dan tidak memiliki permission review:moderate"
// @Failure 404 {object} model.ErrorResponse "Ulasan tidak ditemukan"
// @Router /reviews/{id} [delete]
func (s *ReviewService) DeleteReview(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	user, ok := helper.CurrentUser(c)
	if !ok {
		return helper.Unauthorized("belum terautentikasi")
	}

	reviewID := c.Params("id")
	anyOwner := s.perms.Can(user.RoleName, "review:moderate")

	if err := s.repo.Delete(ctx, reviewID, user.ID, anyOwner); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return helper.NotFound("ulasan tidak ditemukan")
		}
		if errors.Is(err, repository.ErrNotOwner) {
			return helper.Forbidden("hanya pemilik ulasan atau moderator yang dapat menghapus ulasan")
		}
		return helper.Internal(err)
	}
	return helper.NoContent(c)
}
