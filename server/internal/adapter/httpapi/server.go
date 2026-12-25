package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/httpapi/oapi"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// server は、API 定義から生成したインターフェース（oapi.StrictServerInterface）を実装する。
// 各メソッドは、成功のレスポンスを返すか、ドメインのエラーを返す（エラーは writeError が変換する）。
type server struct {
	logger      *slog.Logger     // 項目ごとに結果を返すエンドポイント（まとめて完了）の、内部のエラーの記録に使う
	now         func() time.Time // 応答に含める日付の判定に使う（Deps.Now）
	accounts    AccountService
	households  HouseholdService
	members     MembershipService
	invitations InvitationService
	species     SpeciesService
	locations   LocationService
	plants      PlantService
	tasks       CareTaskService
	records     CareRecordService
	today       TodayService
	notes       NoteService
	calendar    CalendarService
	suggestions SuggestionService
}

var _ oapi.StrictServerInterface = (*server)(nil)

func (s *server) GetMe(ctx context.Context, _ oapi.GetMeRequestObject) (oapi.GetMeResponseObject, error) {
	return oapi.GetMe200JSONResponse(toMe(currentUser(ctx))), nil
}

// DeleteMe は、アカウントを削除する（要件1-6・1-7）。オーナー権限を移す必要があれば、移すべき世帯の一覧を 409 で返す。
func (s *server) DeleteMe(ctx context.Context, req oapi.DeleteMeRequestObject) (oapi.DeleteMeResponseObject, error) {
	var code string
	if req.Body != nil && req.Body.AppleAuthorizationCode != nil {
		code = *req.Body.AppleAuthorizationCode
	}
	err := s.accounts.DeleteAccount(ctx, currentUser(ctx).ID, code)
	var transfer *domain.OwnerTransferRequiredError
	if errors.As(err, &transfer) {
		households := make([]oapi.HouseholdSummary, 0, len(transfer.Households))
		for _, h := range transfer.Households {
			households = append(households, oapi.HouseholdSummary{Id: h.ID, Name: h.Name})
		}
		return oapi.DeleteMe409JSONResponse{Code: oapi.ErrorCodeOwnerTransferRequired, Message: transfer.Error(), Households: households}, nil
	}
	if err != nil {
		return nil, err
	}
	return oapi.DeleteMe204Response{}, nil
}

func (s *server) UpdateMe(ctx context.Context, req oapi.UpdateMeRequestObject) (oapi.UpdateMeResponseObject, error) {
	u, err := s.accounts.UpdateDisplayName(ctx, currentUser(ctx).ID, req.Body.DisplayName)
	if err != nil {
		return nil, err
	}
	return oapi.UpdateMe200JSONResponse(toMe(u)), nil
}

func (s *server) RegisterDevice(ctx context.Context, req oapi.RegisterDeviceRequestObject) (oapi.RegisterDeviceResponseObject, error) {
	d, err := s.accounts.RegisterDevice(ctx, currentUser(ctx).ID, req.Body.FcmToken, req.Body.Platform, req.Body.TimeZone)
	if err != nil {
		return nil, err
	}
	return oapi.RegisterDevice200JSONResponse(oapi.Device{
		Id:         d.ID,
		Platform:   oapi.Platform(d.Platform),
		TimeZone:   d.TimeZone,
		LastSeenAt: d.LastSeenAt.UTC(),
	}), nil
}

func (s *server) UnregisterDevice(ctx context.Context, req oapi.UnregisterDeviceRequestObject) (oapi.UnregisterDeviceResponseObject, error) {
	if err := s.accounts.UnregisterDevice(ctx, currentUser(ctx).ID, req.DeviceId); err != nil {
		return nil, err
	}
	return oapi.UnregisterDevice204Response{}, nil
}

func toMe(u domain.User) oapi.Me {
	return oapi.Me{
		Id:          u.ID,
		DisplayName: u.DisplayName,
		CreatedAt:   u.CreatedAt.UTC(), // 日時は UTC で返す（API の取り決め）
	}
}
