package repository

import "yingce/backend/internal/model"

func (r *Repository) ShortDramaProjects(userID string) ([]model.ShortDramaProject, error) {
	var items []model.ShortDramaProject
	err := r.db.Select("id, user_id, title, aspect_ratio, style, language, script_file_name, status, phase, usage_microcredit, poster_url, created_at, updated_at").
		Where("user_id = ?", userID).Order("updated_at desc").Limit(200).Find(&items).Error
	return items, err
}

func (r *Repository) ShortDramaProject(userID, id string) (*model.ShortDramaProject, error) {
	return firstOrNil[model.ShortDramaProject](r.db, "id = ? AND user_id = ?", id, userID)
}

func (r *Repository) SaveShortDramaProject(item *model.ShortDramaProject) error {
	return r.db.Save(item).Error
}

func (r *Repository) DeleteShortDramaProject(userID, id string) error {
	return r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&model.ShortDramaProject{}).Error
}

func (r *Repository) ShortDramaProjectsByStatus(status string) ([]model.ShortDramaProject, error) {
	var items []model.ShortDramaProject
	err := r.db.Where("status = ?", status).Limit(500).Find(&items).Error
	return items, err
}
