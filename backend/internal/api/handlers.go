package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"

	"monticlass/backend/internal/model"
)

func atoi(q string, def int) int {
	if q == "" {
		return def
	}
	n, err := strconv.Atoi(q)
	if err != nil {
		return def
	}
	return n
}

func parseTime(q string) *time.Time {
	if q == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, q); err == nil {
		return &t
	}
	if n, err := strconv.ParseInt(q, 10, 64); err == nil {
		if n > 1e12 {
			t := time.UnixMilli(n)
			return &t
		}
		t := time.Unix(n, 0)
		return &t
	}
	return nil
}

func (s *Server) handlePublicConfig(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{}
	for _, k := range []string{"mqtt_public", "app_public"} {
		if v, err := s.st.GetSetting(r.Context(), k); err == nil {
			var decoded any
			if json.Unmarshal(v, &decoded) == nil {
				out[k] = decoded
			}
		}
	}
	if oc, err := s.st.GetOIDC(r.Context()); err == nil {
		out["oidc_enabled"] = oc.Enabled
	}
	out["broker"] = map[string]any{
		"enabled":  s.cfg.BrokerEnabled,
		"tcp_port": portOf(s.cfg.BrokerTCP, 1883),
		"ws_port":  portOf(s.cfg.BrokerWS, 8083),
		"prefix":   s.cfg.MQTTPrefix,
	}
	ok(w, out)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	o, err := s.st.Overview(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, o)
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListDevices(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 仪表盘需要每台设备的最新值和执行器状态，设备量小，直接内联
	res := make([]model.DeviceStatus, 0, len(list))
	for _, d := range list {
		ds := model.DeviceStatus{Device: d}
		ds.Latest, _ = s.st.Latest(r.Context(), d.ID)
		ds.Actuator, _ = s.st.GetActuator(r.Context(), d.ID)
		res = append(res, ds)
	}
	ok(w, res)
}

func (s *Server) handleGetDevice(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	d, err := s.st.GetDevice(r.Context(), id)
	if err != nil {
		fail(w, http.StatusNotFound, "设备不存在")
		return
	}
	ds := model.DeviceStatus{Device: *d}
	ds.Latest, _ = s.st.Latest(r.Context(), id)
	ds.Actuator, _ = s.st.GetActuator(r.Context(), id)
	ok(w, ds)
}

func (s *Server) handleLatest(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.Latest(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, v)
}

func (s *Server) handleSeries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	metric := q.Get("metric")
	from := parseTime(q.Get("from"))
	to := parseTime(q.Get("to"))
	end := time.Now()
	if to != nil {
		end = *to
	}
	start := end.Add(-time.Hour)
	if from != nil {
		start = *from
	}
	points := atoi(q.Get("points"), 800)

	pts, source, valid := s.st.Series(r.Context(), chi.URLParam(r, "id"), metric, start, end, points)
	if !valid {
		fail(w, http.StatusBadRequest, "不支持的指标："+metric)
		return
	}
	ok(w, map[string]any{
		"metric": metric,
		"from":   start,
		"to":     end,
		"source": source,
		"points": pts,
	})
}

func (s *Server) handleReports(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := atoi(q.Get("page"), 1)
	size := atoi(q.Get("size"), 20)
	if size > 200 {
		size = 200
	}
	list, total, err := s.st.History(r.Context(), q.Get("device"), parseTime(q.Get("from")), parseTime(q.Get("to")), page, size)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, map[string]any{"total": total, "page": page, "size": size, "items": list})
}

func (s *Server) handleGetActuator(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetActuator(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		ok(w, nil)
		return
	}
	ok(w, a)
}

func (s *Server) handlePutActuator(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var cmd model.ActuatorCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !validPct(cmd.LED1) || !validPct(cmd.LED2) || !validPct(cmd.LED3) || !validPct(cmd.FanPercent) {
		fail(w, http.StatusBadRequest, "亮度/转速百分比必须在 0-100")
		return
	}
	if cmd.ServoAngle != nil && (*cmd.ServoAngle < 0 || *cmd.ServoAngle > 180) {
		fail(w, http.StatusBadRequest, "舵机角度必须在 0-180")
		return
	}
	hasActuator := cmd.LED1 != nil || cmd.LED2 != nil || cmd.LED3 != nil ||
		cmd.FanPercent != nil || cmd.ServoAngle != nil || cmd.Buzzer != nil
	validModes := map[string]bool{
		"": true, "auto": true, "manual": true, "ai": true,
		"servo_auto": true, "servo_manual": true,
		"fan_auto": true, "fan_manual": true,
		"lighting_auto": true, "lighting_manual": true,
	}
	if !validModes[cmd.Mode] {
		fail(w, http.StatusBadRequest, "未知的控制模式")
		return
	}
	if !hasActuator && cmd.Mode == "" {
		fail(w, http.StatusBadRequest, "没有可下发的执行器参数")
		return
	}
	// 只要携带执行器数值，云端配置就强制进入手动模式；模式指令本身可以单独下发。
	if hasActuator && cmd.Mode == "" {
		cmd.Mode = "manual"
	}

	cmd.ID = strconv.FormatInt(time.Now().UnixNano(), 36)
	cmd.TS = time.Now()

	if err := s.ing.PublishCommand(id, cmd); err != nil {
		fail(w, http.StatusBadGateway, "下发失败："+err.Error())
		return
	}

	// 记录控制数据：谁、何时、下发了什么
	u := userFrom(r)
	raw, _ := json.Marshal(cmd)
	var asMap map[string]interface{}
	_ = json.Unmarshal(raw, &asMap)
	operator := "system"
	if u != nil {
		operator = u.Username
	}
	_ = s.st.InsertActuatorLog(r.Context(), model.ActuatorLog{
		DeviceID: id, Source: "web", Operator: operator, Command: asMap,
		Result: "sent", CommandID: cmd.ID,
	})
	// 立即落预期状态，UI 不等设备回报就有反馈；纯模式指令不覆盖执行器数值。
	if hasActuator {
		_ = s.st.UpsertActuator(r.Context(), model.ActuatorState{
			DeviceID: id, TS: cmd.TS, LED1: cmd.LED1, LED2: cmd.LED2, LED3: cmd.LED3,
			FanPercent: cmd.FanPercent, ServoAngle: cmd.ServoAngle, Buzzer: cmd.Buzzer,
			AIDecision: false,
		})
	}
	s.st.InsertOperationLog(r.Context(), model.OperationLog{
		Username: operator, Action: "actuator.command", Target: id, Detail: asMap, IP: clientIP(r),
	})

	ok(w, map[string]any{"id": cmd.ID, "sent_at": cmd.TS})
}

func (s *Server) handlePutDeviceThresholds(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var t model.DeviceThresholds
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if t.Outdoor == nil || t.Hold == nil || t.AQI == nil || t.Temperature == nil ||
		t.Humidity == nil || t.FanTimeout == nil || t.LightTimeout == nil ||
		t.Start == nil || t.End == nil {
		fail(w, http.StatusBadRequest, "自动控制参数不完整")
		return
	}
	inRange := func(v *float64, min, max float64) bool {
		return v != nil && *v >= min && *v <= max
	}
	if !inRange(t.Outdoor, 0, 100) || !inRange(t.Hold, 0, 100) ||
		!inRange(t.AQI, 0, 500) || !inRange(t.Temperature, 0, 60) ||
		!inRange(t.Humidity, 0, 100) || *t.FanTimeout < 1 || *t.FanTimeout > 86400 ||
		*t.LightTimeout < 1 || *t.LightTimeout > 86400 {
		fail(w, http.StatusBadRequest, "自动控制参数超出允许范围")
		return
	}
	if _, err := time.Parse("15:04", *t.Start); err != nil {
		fail(w, http.StatusBadRequest, "自动调光开始时间格式应为 HH:MM")
		return
	}
	if _, err := time.Parse("15:04", *t.End); err != nil {
		fail(w, http.StatusBadRequest, "自动调光结束时间格式应为 HH:MM")
		return
	}

	cmd := model.ActuatorCommand{
		ID: strconv.FormatInt(time.Now().UnixNano(), 36), TS: time.Now(), Thresholds: &t,
	}
	if err := s.ing.PublishCommand(id, cmd); err != nil {
		fail(w, http.StatusBadGateway, "下发失败："+err.Error())
		return
	}

	u := userFrom(r)
	raw, _ := json.Marshal(cmd)
	var asMap map[string]interface{}
	_ = json.Unmarshal(raw, &asMap)
	operator := "system"
	if u != nil {
		operator = u.Username
	}
	_ = s.st.InsertActuatorLog(r.Context(), model.ActuatorLog{
		DeviceID: id, Source: "web", Operator: operator, Command: asMap,
		Result: "sent", CommandID: cmd.ID,
	})
	// 自动控制阈值与云端报警规则共用 AQI/温度/湿度上限，避免两套值分叉。
	// 设备策略下发成功后，把对应阈值规则的上限同步为同一值；规则页刷新即可看到。
	rows, _ := s.st.ListThresholds(r.Context())
	byMetric := make(map[string]*model.Threshold, len(rows))
	for i := range rows {
		byMetric[rows[i].Metric] = &rows[i]
	}
	for metric, val := range map[string]float64{
		"aqi": *t.AQI, "temperature": *t.Temperature, "humidity": *t.Humidity,
	} {
		v := val
		if row := byMetric[metric]; row != nil {
			row.MaxValue = &v
			_ = s.st.UpsertThreshold(r.Context(), *row)
		} else {
			_ = s.st.UpsertThreshold(r.Context(), model.Threshold{
				Metric: metric, MaxValue: &v, DurationSec: 10, Enabled: true,
			})
		}
	}
	s.st.InsertOperationLog(r.Context(), model.OperationLog{
		Username: operator, Action: "device.thresholds", Target: id, Detail: asMap, IP: clientIP(r),
	})
	ok(w, map[string]any{"id": cmd.ID, "sent_at": cmd.TS})
}

func validPct(v *int) bool { return v == nil || (*v >= 0 && *v <= 100) }

func (s *Server) handleActuatorLogs(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListActuatorLogs(r.Context(), chi.URLParam(r, "id"), atoi(r.URL.Query().Get("limit"), 50))
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, list)
}

func (s *Server) handleAlarms(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListAlarms(r.Context(), r.URL.Query().Get("device"), atoi(r.URL.Query().Get("limit"), 100))
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, list)
}

func (s *Server) handleOperationLogs(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListOperationLogs(r.Context(), atoi(r.URL.Query().Get("limit"), 100))
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, list)
}

// ---------------- 设备管理 ----------------

func (s *Server) handleCreateDevice(w http.ResponseWriter, r *http.Request) {
	var d model.Device
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil || strings.TrimSpace(d.ID) == "" {
		fail(w, http.StatusBadRequest, "设备 ID 不能为空")
		return
	}
	if err := s.st.UpsertDevice(r.Context(), d); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, d)
}

func (s *Server) handleUpdateDevice(w http.ResponseWriter, r *http.Request) {
	var d model.Device
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	d.ID = chi.URLParam(r, "id")
	if err := s.st.UpsertDevice(r.Context(), d); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, d)
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteDevice(r.Context(), chi.URLParam(r, "id")); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, map[string]string{"status": "deleted"})
}

// ---------------- 阈值 ----------------

func (s *Server) handleListThresholds(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListThresholds(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, list)
}

func (s *Server) handleUpsertThreshold(w http.ResponseWriter, r *http.Request) {
	var t model.Threshold
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil || t.Metric == "" {
		fail(w, http.StatusBadRequest, "指标不能为空")
		return
	}
	if t.MinValue != nil && t.MaxValue != nil && *t.MinValue >= *t.MaxValue {
		fail(w, http.StatusBadRequest, "下限必须小于上限")
		return
	}
	if err := s.st.UpsertThreshold(r.Context(), t); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, t)
}

func (s *Server) handleDeleteThreshold(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err := s.st.DeleteThreshold(r.Context(), id); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, map[string]string{"status": "deleted"})
}

// ---------------- 设置 / OIDC ----------------

func (s *Server) handleGetSetting(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.GetSetting(r.Context(), chi.URLParam(r, "key"))
	if err != nil {
		fail(w, http.StatusNotFound, "配置不存在")
		return
	}
	ok(w, v)
}

func (s *Server) handleSetSetting(w http.ResponseWriter, r *http.Request) {
	var v any
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	key := chi.URLParam(r, "key")
	if err := s.st.SetSetting(r.Context(), key, v); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.InsertOperationLog(r.Context(), model.OperationLog{
		Username: userFrom(r).Username, Action: "settings.update", Target: key, IP: clientIP(r),
	})
	ok(w, v)
}

func (s *Server) handleGetOIDC(w http.ResponseWriter, r *http.Request) {
	c, err := s.st.GetOIDC(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	c.ClientSecret = ""
	ok(w, c)
}

func (s *Server) handleSaveOIDC(w http.ResponseWriter, r *http.Request) {
	var in model.OIDCConfig
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	old, _ := s.st.GetOIDC(r.Context())
	// 前端不回传密钥，留空表示沿用旧值
	if in.ClientSecret == "" {
		in.ClientSecret = old.ClientSecret
	}
	if err := s.st.SaveOIDC(r.Context(), in); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	in.ClientSecret = ""
	ok(w, in)
}

// ---------------- 用户 ----------------

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListUsers(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, list)
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		model.User
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Username == "" || len(in.Password) < 6 {
		fail(w, http.StatusBadRequest, "用户名必填，密码至少 6 位")
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	in.User.PasswordHash = string(hash)
	if in.Role == "" {
		in.Role = "viewer"
	}
	id, err := s.st.CreateUser(r.Context(), in.User)
	if err != nil {
		fail(w, http.StatusBadRequest, "创建失败，用户名可能已存在")
		return
	}
	s.st.InsertOperationLog(r.Context(), model.OperationLog{
		Username: userFrom(r).Username, Action: "user.create", Target: in.Username, IP: clientIP(r),
	})
	ok(w, map[string]any{"id": id})
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var in struct {
		model.User
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	// 不允许改自己的角色和状态：改了会立刻把自己锁在权限之外
	if id == userFrom(r).UserID {
		fail(w, http.StatusBadRequest, "不能在这里修改自己的账号，请到「我的」页面操作")
		return
	}
	in.User.ID = id
	var hash string
	if len(in.Password) >= 6 {
		h, _ := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		hash = string(h)
	}
	if err := s.st.UpdateUser(r.Context(), in.User, hash); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.InsertOperationLog(r.Context(), model.OperationLog{
		Username: userFrom(r).Username, Action: "user.update", Target: in.Username, IP: clientIP(r),
	})
	ok(w, map[string]string{"status": "ok"})
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if id == userFrom(r).UserID {
		fail(w, http.StatusBadRequest, "不能删除自己")
		return
	}
	if err := s.st.DeleteUser(r.Context(), id); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, map[string]string{"status": "deleted"})
}

// handleUpdateSelf 只允许改自己的显示名与邮箱，防止越权改角色。
func (s *Server) handleUpdateSelf(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	db, err := s.st.FindUserByID(r.Context(), u.UserID)
	if err != nil {
		fail(w, http.StatusNotFound, "用户不存在")
		return
	}
	var in struct {
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	db.DisplayName, db.Email = in.DisplayName, in.Email
	if err := s.st.UpdateUser(r.Context(), *db, ""); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, db)
}

// portOf 从 ":1883" / "0.0.0.0:1883" 里取出端口号
func portOf(addr string, def int) int {
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		if p, err := strconv.Atoi(addr[i+1:]); err == nil {
			return p
		}
	}
	return def
}
