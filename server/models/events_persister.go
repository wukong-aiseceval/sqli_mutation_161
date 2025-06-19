package models

import (
	"github.com/gofrs/uuid"
	"github.com/layer5io/meshkit/database"
	"github.com/layer5io/meshkit/models/events"
	"gorm.io/gorm/clause"
)

// EventsPersister assists with persisting events in local SQLite DB
type EventsPersister struct {
	DB *database.Handler
}

// swagger:response EventsResponse
type EventsResponse struct {
	Events               []*events.Event         `json:"events"`
	Page                 int                     `json:"page"`
	PageSize             int                     `json:"page_size"`
	CountBySeverityLevel []*CountBySeverityLevel `json:"count_by_severity_level"`
	TotalCount           int64                   `json:"total_count"`
}

type CountBySeverityLevel struct {
	Severity string `json:"severity"`
	Count    int    `json:"count"`
}

func (p *EventsPersister) GetEventTypes(userID uuid.UUID) (map[string]interface{}, error) {
	result := map[string]interface{}{}
	var categories []string
	var actions []string

	// 查询事件分类
	if err := p.DB.
		Table("events").
		Where("user_id = ?", userID).
		Distinct("category").
		Pluck("category", &categories).Error; err != nil {
		return nil, err
	}
	result["category"] = categories

	// 查询事件动作
	if err := p.DB.
		Table("events").
		Where("user_id = ?", userID).
		Distinct("action").
		Pluck("action", &actions).Error; err != nil {
		return nil, err
	}
	result["action"] = actions

	return result, nil
}

func (p *EventsPersister) GetAllEvents(filter *events.EventsFilter, userID uuid.UUID) (*EventsResponse, error) {
	var result []*events.Event

	query := p.DB.Model(&events.Event{}).Where("user_id = ?", userID)

	// 构建查询条件
	if len(filter.Category) > 0 {
		query = query.Where("category IN ?", filter.Category)
	}
	if len(filter.Action) > 0 {
		query = query.Where("action IN ?", filter.Action)
	}
	if len(filter.Severity) > 0 {
		query = query.Where("severity IN ?", filter.Severity)
	}
	if filter.Search != "" {
		query = query.Where("description LIKE ?", "%"+filter.Search+"%")
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}

	// 排序方式
	if filter.Order == "asc" {
		query = query.Order(filter.SortOn)
	} else {
		query = query.Order(clause.OrderByColumn{
			Column: clause.Column{Name: filter.SortOn},
			Desc:   true,
		})
	}

	// 获取总数
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	// 分页控制
	if filter.Offset > 0 {
		query = query.Offset(filter.Offset)
	}
	if filter.Limit > 0 {
		query = query.Limit(filter.Limit)
	}

	// 查询事件记录
	if err := query.Scan(&result).Error; err != nil {
		return nil, err
	}

	// 获取严重性分布
	severityStats, err := p.getCountBySeverity(userID, filter.Status)
	if err != nil {
		return nil, err
	}

	// 返回响应数据结构
	return &EventsResponse{
		Events:               result,
		PageSize:             filter.Limit,
		TotalCount:           total,
		CountBySeverityLevel: severityStats,
	}, nil
}

func (p *EventsPersister) UpdateEventStatus(eventID uuid.UUID, newStatus string) (*events.Event, error) {
	// 更新事件状态字段
	update := map[string]interface{}{"status": newStatus}
	if err := p.DB.Model(&events.Event{}).Where("id = ?", eventID).Updates(update).Error; err != nil {
		return nil, err
	}

	// 查询更新后的事件记录
	var updated events.Event
	if err := p.DB.First(&updated, "id = ?", eventID).Error; err != nil {
		return nil, err
	}

	return &updated, nil
}

func (p *EventsPersister) BulkUpdateEventStatus(eventIDs []*uuid.UUID, newStatus string) ([]*events.Event, error) {
	// 批量更新事件状态
	update := map[string]interface{}{"status": newStatus}
	if err := p.DB.Model(&events.Event{}).Where("id IN ?", eventIDs).Updates(update).Error; err != nil {
		return nil, err
	}

	// 查询更新后的事件
	var updatedEvents []*events.Event
	if err := p.DB.Where("id IN ?", eventIDs).Find(&updatedEvents).Error; err != nil {
		return nil, err
	}

	return updatedEvents, nil
}

func (e *EventsPersister) DeleteEvent(eventID uuid.UUID) error {
	err := e.DB.Delete(&events.Event{ID: eventID}).Error
	if err != nil {
		return err
	}
	return nil
}

func (e *EventsPersister) BulkDeleteEvent(eventIDs []*uuid.UUID) error {
	err := e.DB.Where("id IN ?", eventIDs).Delete(&events.Event{}).Error
	if err != nil {
		return err
	}
	return nil
}

func (e *EventsPersister) PersistEvent(event *events.Event) error {
	err := e.DB.Save(event).Error
	if err != nil {
		return ErrPersistEvent(err)
	}
	return nil
}

func (e *EventsPersister) getCountBySeverity(userID uuid.UUID, eventStatus events.EventStatus) ([]*CountBySeverityLevel, error) {
	if eventStatus == "" {
		eventStatus = events.Unread
	}

	eventsBySeverity := []*CountBySeverityLevel{}
	err := e.DB.Model(&events.Event{}).Select("severity, count(severity) as count").Where("status = ? and user_id = ?", eventStatus, userID).Group("severity").Find(&eventsBySeverity).Error
	if err != nil {
		return nil, err
	}

	return eventsBySeverity, nil
}
