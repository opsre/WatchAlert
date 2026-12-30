package models

type UserRole struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Permissions []UserPermissions `json:"permissions" gorm:"permissions;serializer:json"`
	UpdateAt    int64             `json:"updateAt"`
}
