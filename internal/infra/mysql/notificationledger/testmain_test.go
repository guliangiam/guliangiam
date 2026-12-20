package notificationledger

import (
	"os"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/crypto/cryptotest"
)

// TestMain 配置固定测试加密 key：recipient_enc 是 v2 信封列，
// 未配置密钥时进程会 panic（DB-058 禁止明文回退）。
func TestMain(m *testing.M) {
	cryptotest.Configure()
	os.Exit(m.Run())
}
