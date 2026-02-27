package ds

type Subjserv struct {
	ID           uint   `gorm:"primaryKey"`
	FlightServID uint   `gorm:"not null;uniqueIndex:idx_flight_service"`
	ServiceID    uint   `gorm:"not null;uniqueIndex:idx_flight_service"`
	Quantity     int    `gorm:"default:1"`
	Price        string `gorm:"type:varchar(15)"`
	Result       string `gorm:"type:varchar(255);default:''"` // Новое поле для 8-й ЛР

	FlightServ FlightServ   `gorm:"foreignKey:FlightServID"`
	Service    ASGARService `gorm:"foreignKey:ServiceID"`
}
