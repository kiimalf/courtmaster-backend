package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"courtmaster-backend/app/model"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type ReviewRepository interface {
	EnsureIndexes(ctx context.Context) error
	Create(ctx context.Context, review *model.CourtReview) error
	FindByID(ctx context.Context, reviewID string) (*model.CourtReview, error)
	FindByCourtID(ctx context.Context, courtID int64) ([]model.CourtReview, error)
	AddReply(ctx context.Context, reviewID string, reply model.ReviewReply) error
	VoteHelpful(ctx context.Context, reviewID string, userID int64) error
	Delete(ctx context.Context, reviewID string, userID int64, anyOwner bool) error
	GetCourtSummary(ctx context.Context, courtID int64) (*model.ReviewSummary, error)
}

type reviewMongoRepo struct {
	col *mongo.Collection
}

type reviewDoc struct {
	ID        bson.ObjectID       `bson:"_id,omitempty"`
	CourtID   int64               `bson:"court_id"`
	UserID    int64               `bson:"user_id"`
	UserName  string              `bson:"user_name"`
	Rating    int                 `bson:"rating"`
	Comment   string              `bson:"comment"`
	Tags      []string            `bson:"tags"`
	HelpfulBy []int64             `bson:"helpful_by"`
	Replies   []model.ReviewReply `bson:"replies"`
	CreatedAt time.Time           `bson:"created_at"`
}

func NewReviewRepository(db *mongo.Database) ReviewRepository {
	col := db.Collection("court_reviews")
	return &reviewMongoRepo{col: col}
}

// EnsureIndexes membuat indeks compound unique (court_id, user_id) dan multikey (court_id, tags)
func (r *reviewMongoRepo) EnsureIndexes(ctx context.Context) error {
	models := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "court_id", Value: 1}, {Key: "user_id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "court_id", Value: 1}, {Key: "tags", Value: 1}},
		},
	}
	_, err := r.col.Indexes().CreateMany(ctx, models)
	return err
}

func (r *reviewMongoRepo) Create(ctx context.Context, rev *model.CourtReview) error {
	doc := reviewDoc{
		CourtID:   rev.CourtID,
		UserID:    rev.UserID,
		UserName:  rev.UserName,
		Rating:    rev.Rating,
		Comment:   rev.Comment,
		Tags:      rev.Tags,
		HelpfulBy: []int64{},
		Replies:   []model.ReviewReply{},
		CreatedAt: time.Now(),
	}

	res, err := r.col.InsertOne(ctx, doc)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrConflict
		}
		return fmt.Errorf("reviewRepo.Create: %w", err)
	}
	if oid, ok := res.InsertedID.(bson.ObjectID); ok {
		rev.ID = oid.Hex()
		rev.CreatedAt = doc.CreatedAt
	}
	return nil
}

func (r *reviewMongoRepo) FindByID(ctx context.Context, reviewID string) (*model.CourtReview, error) {
	objID, err := bson.ObjectIDFromHex(reviewID)
	if err != nil {
		return nil, ErrNotFound
	}
	var doc reviewDoc
	err = r.col.FindOne(ctx, bson.M{"_id": objID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	return &model.CourtReview{
		ID:        doc.ID.Hex(),
		CourtID:   doc.CourtID,
		UserID:    doc.UserID,
		UserName:  doc.UserName,
		Rating:    doc.Rating,
		Comment:   doc.Comment,
		Tags:      doc.Tags,
		HelpfulBy: doc.HelpfulBy,
		Replies:   doc.Replies,
		CreatedAt: doc.CreatedAt,
	}, nil
}

func (r *reviewMongoRepo) FindByCourtID(ctx context.Context, courtID int64) ([]model.CourtReview, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.col.Find(ctx, bson.M{"court_id": courtID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var docs []reviewDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}

	reviews := make([]model.CourtReview, 0, len(docs))
	for _, d := range docs {
		reviews = append(reviews, model.CourtReview{
			ID:        d.ID.Hex(),
			CourtID:   d.CourtID,
			UserID:    d.UserID,
			UserName:  d.UserName,
			Rating:    d.Rating,
			Comment:   d.Comment,
			Tags:      d.Tags,
			HelpfulBy: d.HelpfulBy,
			Replies:   d.Replies,
			CreatedAt: d.CreatedAt,
		})
	}
	return reviews, nil
}

func (r *reviewMongoRepo) AddReply(ctx context.Context, reviewID string, reply model.ReviewReply) error {
	objID, err := bson.ObjectIDFromHex(reviewID)
	if err != nil {
		return ErrNotFound
	}
	update := bson.M{
		"$push": bson.M{
			"replies": bson.M{
				"$each":  []model.ReviewReply{reply},
				"$slice": -50,
			},
		},
	}
	res, err := r.col.UpdateOne(ctx, bson.M{"_id": objID}, update)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *reviewMongoRepo) VoteHelpful(ctx context.Context, reviewID string, userID int64) error {
	objID, err := bson.ObjectIDFromHex(reviewID)
	if err != nil {
		return err
	}
	update := bson.M{
		"$addToSet": bson.M{"helpful_by": userID},
	}
	_, err = r.col.UpdateOne(ctx, bson.M{"_id": objID}, update)
	return err
}

func (r *reviewMongoRepo) Delete(ctx context.Context, reviewID string, userID int64, anyOwner bool) error {
	objID, err := bson.ObjectIDFromHex(reviewID)
	if err != nil {
		return ErrNotFound
	}
	filter := bson.M{"_id": objID}
	if !anyOwner {
		filter["user_id"] = userID
	}
	res, err := r.col.DeleteOne(ctx, filter)
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		if !anyOwner {
			count, countErr := r.col.CountDocuments(ctx, bson.M{"_id": objID})
			if countErr != nil {
				return countErr
			}
			if count > 0 {
				return ErrNotOwner
			}
		}
		return ErrNotFound
	}
	return nil
}

func (r *reviewMongoRepo) GetCourtSummary(ctx context.Context, courtID int64) (*model.ReviewSummary, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"court_id": courtID}}},
		{{Key: "$facet", Value: bson.M{
			"stats": bson.A{
				bson.M{"$group": bson.M{
					"_id":           nil,
					"avg_rating":    bson.M{"$avg": "$rating"},
					"total_reviews": bson.M{"$sum": 1},
				}},
			},
			"distribution": bson.A{
				bson.M{"$group": bson.M{
					"_id":   "$rating",
					"total": bson.M{"$sum": 1},
				}},
			},
			"top_tags": bson.A{
				bson.M{"$unwind": "$tags"},
				bson.M{"$group": bson.M{
					"_id":   "$tags",
					"total": bson.M{"$sum": 1},
				}},
				bson.M{"$sort": bson.D{{Key: "total", Value: -1}, {Key: "_id", Value: 1}}},
				bson.M{"$limit": 5},
			},
		}}},
	}

	cursor, err := r.col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("reviewRepo.GetCourtSummary: %w", err)
	}
	defer cursor.Close(ctx)

	var out []struct {
		Stats []struct {
			AvgRating    float64 `bson:"avg_rating"`
			TotalReviews int     `bson:"total_reviews"`
		} `bson:"stats"`
		Distribution []struct {
			Rating int `bson:"_id"`
			Total  int `bson:"total"`
		} `bson:"distribution"`
		TopTags []struct {
			Tag   string `bson:"_id"`
			Total int    `bson:"total"`
		} `bson:"top_tags"`
	}
	if err := cursor.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("reviewRepo.GetCourtSummary.All: %w", err)
	}

	summary := &model.ReviewSummary{
		CourtID:      courtID,
		Distribution: map[string]int{"1": 0, "2": 0, "3": 0, "4": 0, "5": 0},
		TopTags:      []model.TagCount{},
	}
	if len(out) == 0 {
		return summary, nil
	}
	if len(out[0].Stats) > 0 {
		summary.TotalReviews = out[0].Stats[0].TotalReviews
		summary.AverageRating = float64(int(out[0].Stats[0].AvgRating*100+0.5)) / 100
	}
	for _, d := range out[0].Distribution {
		summary.Distribution[strconv.Itoa(d.Rating)] = d.Total
	}
	for _, t := range out[0].TopTags {
		summary.TopTags = append(summary.TopTags, model.TagCount{Tag: t.Tag, Total: t.Total})
	}

	return summary, nil
}
