package handlers

import (
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/warui/event-ticketing-api/internal/models"
	"gorm.io/gorm"
)

type TrendingCache struct {
	Events    []TrendingEvent
	UpdatedAt time.Time
	mutex     sync.RWMutex
}

type TrendingHandler struct {
	db    *gorm.DB
	cache *TrendingCache
}

const CACHE_DURATION = 5 * time.Minute // Cache for 5 minutes

func NewTrendingHandler(db *gorm.DB) *TrendingHandler {
	return &TrendingHandler{
		db: db,
		cache: &TrendingCache{
			Events:    make([]TrendingEvent, 0),
			UpdatedAt: time.Time{},
		},
	}
}

type TrendingEvent struct {
	models.Event
	TrendingScore    float64 `json:"trending_score"`
	TotalSold        int     `json:"total_sold"`
	TotalCapacity    int     `json:"total_capacity"`
	SelloutPercentage float64 `json:"sellout_percentage"`
	ViewCount        int     `json:"view_count"`
}

// isCacheValid checks if the cache is still valid
func (h *TrendingHandler) isCacheValid() bool {
	h.cache.mutex.RLock()
	defer h.cache.mutex.RUnlock()
	return time.Since(h.cache.UpdatedAt) < CACHE_DURATION
}

// getCachedEvents returns cached events if valid
func (h *TrendingHandler) getCachedEvents(limit int) []TrendingEvent {
	h.cache.mutex.RLock()
	defer h.cache.mutex.RUnlock()
	
	if len(h.cache.Events) <= limit {
		return h.cache.Events
	}
	return h.cache.Events[:limit]
}

// updateCache updates the cache with new trending events
func (h *TrendingHandler) updateCache(events []TrendingEvent) {
	h.cache.mutex.Lock()
	defer h.cache.mutex.Unlock()
	
	h.cache.Events = events
	h.cache.UpdatedAt = time.Now()
}

// calculateTrendingEvents performs the actual trending calculation
func (h *TrendingHandler) calculateTrendingEvents() ([]TrendingEvent, error) {
	// Get published events with ticket types
	var events []models.Event
	if err := h.db.Where("status = ? AND start_date > ?", models.EventStatusPublished, time.Now()).
		Preload("TicketTypes").
		Preload("Organizer").
		Find(&events).Error; err != nil {
		return nil, err
	}

	// Return empty array if no events
	if len(events) == 0 {
		return []TrendingEvent{}, nil
	}

	// Calculate trending scores
	trendingEvents := make([]TrendingEvent, 0, len(events))
	now := time.Now()

	for _, event := range events {
		// Calculate ticket sales metrics
		totalSold := 0
		totalCapacity := 0
		for _, ticketType := range event.TicketTypes {
			totalSold += ticketType.Sold
			totalCapacity += ticketType.Quantity
		}

		selloutPercentage := 0.0
		if totalCapacity > 0 {
			selloutPercentage = float64(totalSold) / float64(totalCapacity)
		}

		// Calculate time-based scores
		daysUntilEvent := event.StartDate.Sub(now).Hours() / 24
		timeScore := 0.0
		if daysUntilEvent <= 30 && daysUntilEvent > 0 {
			timeScore = (30 - daysUntilEvent) / 30 * 20
		}

		// Calculate recency score
		daysOld := now.Sub(event.CreatedAt).Hours() / 24
		recencyScore := 0.0
		if daysOld <= 7 {
			recencyScore = (7 - daysOld) / 7 * 15
		}

		// Calculate trending score with weighted factors
		trendingScore := 
			(selloutPercentage * 40) +           // 40% weight for ticket sales
			(boolToFloat(event.IsFeatured) * 25) + // 25% weight for featured events
			timeScore +                          // 20% weight for time proximity
			recencyScore +                       // 15% weight for recency
			(boolToFloat(totalSold > 0) * 10)    // 10% bonus for any sales

		trendingEvent := TrendingEvent{
			Event:             event,
			TrendingScore:     trendingScore,
			TotalSold:         totalSold,
			TotalCapacity:     totalCapacity,
			SelloutPercentage: selloutPercentage,
			ViewCount:         0, // TODO: Implement view tracking
		}

		trendingEvents = append(trendingEvents, trendingEvent)
	}

	// Sort by trending score (descending) using Go's built-in sort
	sort.Slice(trendingEvents, func(i, j int) bool {
		return trendingEvents[i].TrendingScore > trendingEvents[j].TrendingScore
	})

	return trendingEvents, nil
}

// GetTrendingEvents returns events sorted by trending score with caching
func (h *TrendingHandler) GetTrendingEvents(c *gin.Context) {
	limitStr := c.DefaultQuery("limit", "6")
	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 {
		limit = 6
	}

	// Check if cache is valid
	if h.isCacheValid() {
		cachedEvents := h.getCachedEvents(limit)
		c.JSON(http.StatusOK, cachedEvents)
		return
	}

	// Calculate fresh trending events
	trendingEvents, err := h.calculateTrendingEvents()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch events"})
		return
	}

	// Update cache
	h.updateCache(trendingEvents)

	// Return limited results
	if len(trendingEvents) > limit {
		trendingEvents = trendingEvents[:limit]
	}

	c.JSON(http.StatusOK, trendingEvents)
}

// GetTrendingByCategory returns trending events for a specific category
func (h *TrendingHandler) GetTrendingByCategory(c *gin.Context) {
	category := c.Param("category")
	limitStr := c.DefaultQuery("limit", "6")
	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 {
		limit = 6
	}

	var events []models.Event
	if err := h.db.Where("status = ? AND start_date > ? AND category = ?", 
		models.EventStatusPublished, time.Now(), category).
		Preload("TicketTypes").
		Preload("Organizer").
		Find(&events).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch events"})
		return
	}

	// Calculate trending scores for category events
	trendingEvents := make([]TrendingEvent, 0, len(events))
	now := time.Now()

	for _, event := range events {
		// Calculate ticket sales metrics
		totalSold := 0
		totalCapacity := 0
		for _, ticketType := range event.TicketTypes {
			totalSold += ticketType.Sold
			totalCapacity += ticketType.Quantity
		}

		selloutPercentage := 0.0
		if totalCapacity > 0 {
			selloutPercentage = float64(totalSold) / float64(totalCapacity)
		}

		// Calculate time-based scores
		daysUntilEvent := event.StartDate.Sub(now).Hours() / 24
		timeScore := 0.0
		if daysUntilEvent <= 30 && daysUntilEvent > 0 {
			timeScore = (30 - daysUntilEvent) / 30 * 20
		}

		// Calculate recency score
		daysOld := now.Sub(event.CreatedAt).Hours() / 24
		recencyScore := 0.0
		if daysOld <= 7 {
			recencyScore = (7 - daysOld) / 7 * 15
		}

		// Calculate trending score with weighted factors
		trendingScore := 
			(selloutPercentage * 40) +           // 40% weight for ticket sales
			(boolToFloat(event.IsFeatured) * 25) + // 25% weight for featured events
			timeScore +                          // 20% weight for time proximity
			recencyScore +                       // 15% weight for recency
			(boolToFloat(totalSold > 0) * 10)    // 10% bonus for any sales

		trendingEvent := TrendingEvent{
			Event:             event,
			TrendingScore:     trendingScore,
			TotalSold:         totalSold,
			TotalCapacity:     totalCapacity,
			SelloutPercentage: selloutPercentage,
			ViewCount:         0,
		}

		trendingEvents = append(trendingEvents, trendingEvent)
	}

	// Sort by trending score (descending)
	sort.Slice(trendingEvents, func(i, j int) bool {
		return trendingEvents[i].TrendingScore > trendingEvents[j].TrendingScore
	})

	// Limit results
	if len(trendingEvents) > limit {
		trendingEvents = trendingEvents[:limit]
	}

	c.JSON(http.StatusOK, trendingEvents)
}

// GetTrendingByLocation returns trending events for a specific city/location
func (h *TrendingHandler) GetTrendingByLocation(c *gin.Context) {
	city := c.Query("city")
	if city == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "City parameter is required"})
		return
	}

	limitStr := c.DefaultQuery("limit", "6")
	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 {
		limit = 6
	}

	var events []models.Event
	if err := h.db.Where("status = ? AND start_date > ? AND city ILIKE ?", 
		models.EventStatusPublished, time.Now(), "%"+city+"%").
		Preload("TicketTypes").
		Preload("Organizer").
		Find(&events).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch events"})
		return
	}

	c.JSON(http.StatusOK, events)
}

// TrackEventView increments view count for an event (for future analytics)
func (h *TrendingHandler) TrackEventView(c *gin.Context) {
	eventID := c.Param("id")
	
	// TODO: Implement view tracking in database
	// This could be stored in a separate analytics table
	// or added as a field to the events table
	// For now, we just acknowledge the view tracking request
	
	c.JSON(http.StatusOK, gin.H{
		"message": "View tracked", 
		"event_id": eventID,
	})
}

// GetTrendingHealth returns a simple health check for trending endpoints
func (h *TrendingHandler) GetTrendingHealth(c *gin.Context) {
	h.cache.mutex.RLock()
	cacheAge := time.Since(h.cache.UpdatedAt)
	cacheValid := cacheAge < CACHE_DURATION
	eventCount := len(h.cache.Events)
	h.cache.mutex.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"status":       "ok",
		"message":      "Trending API is working",
		"timestamp":    time.Now(),
		"cache_valid":  cacheValid,
		"cache_age":    cacheAge.String(),
		"cached_events": eventCount,
	})
}

// RefreshTrendingCache manually refreshes the trending cache (admin only)
func (h *TrendingHandler) RefreshTrendingCache(c *gin.Context) {
	// Calculate fresh trending events
	trendingEvents, err := h.calculateTrendingEvents()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to refresh cache"})
		return
	}

	// Update cache
	h.updateCache(trendingEvents)

	c.JSON(http.StatusOK, gin.H{
		"message": "Cache refreshed successfully",
		"events_count": len(trendingEvents),
		"timestamp": time.Now(),
	})
}

// Helper function to convert bool to float64
func boolToFloat(b bool) float64 {
	if b {
		return 1.0
	}
	return 0.0
}
