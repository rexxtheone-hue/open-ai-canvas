package model

import "time"

// ShortDramaProject 是 Short Drama Studio 的一部剧：剧本 → 分析 → 角色与场景 → 剧集。
// 分析结果、角色和剧集在 StateJSON 里随流程逐步写入。
type ShortDramaProject struct {
	ID               string    `json:"id" gorm:"primaryKey;size:36"`
	UserID           string    `json:"userId" gorm:"index;size:36"`
	Title            string    `json:"title" gorm:"size:120"`
	AspectRatio      string    `json:"aspectRatio" gorm:"size:12"`
	Style            string    `json:"style" gorm:"size:40"`
	Language         string    `json:"language" gorm:"size:12"`
	ScriptText       string    `json:"-" gorm:"type:text"`
	ScriptFileName   string    `json:"scriptFileName" gorm:"size:200"`
	Status           string    `json:"status" gorm:"size:24"`
	Phase            string    `json:"phase" gorm:"size:24"`
	StateJSON        string    `json:"-" gorm:"type:text"`
	UsageMicrocredit int64     `json:"usageMicrocredits"`
	PosterURL        string    `json:"posterUrl" gorm:"size:500"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt" gorm:"index"`
}
