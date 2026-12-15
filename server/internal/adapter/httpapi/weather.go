package httpapi

import (
	"context"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/httpapi/oapi"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// 天気の機能（weather-advice）のエンドポイント。API 定義を先に追加したので（タスク 1.1）、
// 実装ができるまでは 501 を返す。世帯の位置はタスク 1.3、地名の検索はタスク 2.3 で作る。

func (s *server) SetHouseholdLocation(context.Context, oapi.SetHouseholdLocationRequestObject) (oapi.SetHouseholdLocationResponseObject, error) {
	return nil, domain.ErrNotImplemented
}

func (s *server) ClearHouseholdLocation(context.Context, oapi.ClearHouseholdLocationRequestObject) (oapi.ClearHouseholdLocationResponseObject, error) {
	return nil, domain.ErrNotImplemented
}

func (s *server) SearchPlaces(context.Context, oapi.SearchPlacesRequestObject) (oapi.SearchPlacesResponseObject, error) {
	return nil, domain.ErrNotImplemented
}
