package system

import (
	"net/http"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/config"
	"github.com/stretchr/testify/require"
)

// 逃生姿态启用时，诊断面投影只读布尔与 provider 类型名（设计 §4.3）。
func TestSystemInfo_ProjectsSoftwareKEKPostureWhenEscaped(t *testing.T) {
	original := config.CurrentSoftwareKEKPosture()
	t.Cleanup(func() { config.SetSoftwareKEKPosture(original) })
	config.SetSoftwareKEKPosture(config.SoftwareKEKPosture{
		Escaped:          true,
		ProviderDescribe: "env (environment variables)",
	})

	router := testRouter()
	RegisterChiRoutes(router, nil)
	resp := doRequest(t, router, http.MethodGet, "/api/v1/system/info", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeObject(t, resp)

	require.Equal(t, true, body["softwareKekInProduction"])
	require.Equal(t, "env (environment variables)", body["keyProvider"])
}

// 默认（未逃生）姿态下投影字段省略，响应体键集合保持不变（设计 §4，兼容既有契约）。
func TestSystemInfo_OmitsSoftwareKEKPostureByDefault(t *testing.T) {
	original := config.CurrentSoftwareKEKPosture()
	t.Cleanup(func() { config.SetSoftwareKEKPosture(original) })
	config.SetSoftwareKEKPosture(config.SoftwareKEKPosture{})

	router := testRouter()
	RegisterChiRoutes(router, nil)
	resp := doRequest(t, router, http.MethodGet, "/api/v1/system/info", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeObject(t, resp)

	_, hasPosture := body["softwareKekInProduction"]
	require.False(t, hasPosture, "default posture must omit softwareKekInProduction")
	_, hasProvider := body["keyProvider"]
	require.False(t, hasProvider, "default posture must omit keyProvider")
}
