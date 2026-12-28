package teams

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/AikidoTerraform/terraform-provider-aikido/internal/client"
)

func CreateParentTeam(ctx context.Context, apiClient *client.Client, name string, childTeamIDs []int64) (int64, error) {
	defer InvalidateCache(apiClient)

	var created struct {
		ID json.Number `json:"id"`
	}
	body := map[string]any{
		"name":           name,
		"child_team_ids": append([]int64{}, childTeamIDs...),
	}
	if err := apiClient.Do(ctx, http.MethodPost, BasePath+"/createParentTeam", body, &created); err != nil {
		return 0, err
	}
	id, err := created.ID.Int64()
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id in create parent team response")
	}

	return id, nil
}

func UpdateChildTeams(ctx context.Context, apiClient *client.Client, id int64, childTeamIDs []int64) error {
	defer InvalidateCache(apiClient)

	body := map[string]any{
		"child_team_ids": append([]int64{}, childTeamIDs...),
	}
	return apiClient.Do(ctx, http.MethodPost, DetailPath(id)+"/updateChildTeams", body, nil)
}
