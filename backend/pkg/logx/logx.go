// Package logx 提供项目统一的分级日志能力。
//
// 日志分类：
//   - Debug → info.log   （仅 Config.Debug=true 时输出）
//   - Info  → info.log
//   - Warn  → error.log + stderr 双写
//   - Error → error.log + stderr 双写
//
// Warn/Error 双写 stderr，便于 docker logs / kubectl logs 直接查看。
// 并发安全：inst 指针仅在 sync.Once 内发布，利用 Go 内存模型保证无数据竞争。
package logx

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"gopkg.in/natefinch/lumberjack.v2"
)

// 默认轮转参数，集中管理便于统一调整。
const (
	defaultMaxSize    = 100 // MB
	defaultMaxBackups = 30
	defaultMaxAge     = 30 // 天
)

// Config 日志初始化配置。零值安全：未初始化时退化为 stderr 输出。
type Config struct {
	LogDir     string // 日志目录，空串兜底 ./logs
	MaxSize    int    // 单文件最大 MB，<=0 取默认 100
	MaxBackups int    // 历史日志保留份数，<=0 取默认 30
	MaxAge     int    // 历史日志保留天数，<=0 取默认 30
	Compress   bool   // 是否 gzip 压缩历史日志
	Debug      bool   // 是否开启 Debug 级别输出
}

// logger 内部日志器，构建后不可变，无需加锁。
type logger struct {
	infoLogger  *log.Logger
	errorLogger *log.Logger
	debugOn     bool
	closers     []io.Closer
}

var (
	initOnce sync.Once
	inst     *logger
)

// Init 初始化日志系统，必须在应用启动早期、所有日志调用之前调用一次。
// 重复调用安全：由 sync.Once 保证幂等，第二次及以后为 no-op。
// 注意：若日志调用先于 Init 触发了兜底初始化，Init 将被忽略，
// 因此务必在 main 入口最早处完成初始化。
func Init(cfg Config) {
	initOnce.Do(func() {
		inst = buildFileLogger(cfg)
	})
}

// ensureInitialized 兜底初始化：未调用 Init 时退化为 stderr 输出。
// 与 Init 共用同一个 sync.Once，二者互斥，保证 inst 只构建一次且安全发布。
func ensureInitialized() {
	initOnce.Do(func() {
		inst = buildStderrLogger()
	})
}

// buildFileLogger 构建基于文件（lumberjack 轮转）的日志器。
// Warn/Error 双写 error.log 与 stderr；Info/Debug 仅写 info.log。
func buildFileLogger(cfg Config) *logger {
	logDir := resolveLogDir(cfg.LogDir)
	// 目录创建失败属于不可恢复的启动错误，直接 Fatal 让进程快速失败，
	// 避免后续静默丢日志。
	if err := os.MkdirAll(logDir, 0755); err != nil {
		log.Fatalf("[logx] 创建日志目录失败: dir=%s err=%v", logDir, err)
	}

	infoWriter := newRollingWriter(logDir, "info.log", cfg)
	errorWriter := newRollingWriter(logDir, "error.log", cfg)
	// error 通道双写：文件 + stderr，便于容器化环境直接 docker logs 查看。
	errorMulti := io.MultiWriter(errorWriter, os.Stderr)

	return &logger{
		infoLogger:  log.New(infoWriter, "", 0),
		errorLogger: log.New(errorMulti, "", 0),
		debugOn:     cfg.Debug,
		closers:     []io.Closer{infoWriter, errorWriter},
	}
}

// buildStderrLogger 构建兜底日志器，所有级别均输出到 stderr。
// 不依赖文件系统，避免初始化失败时再次失败。
func buildStderrLogger() *logger {
	return &logger{
		infoLogger:  log.New(os.Stderr, "", 0),
		errorLogger: log.New(os.Stderr, "", 0),
		debugOn:     false,
	}
}

// newRollingWriter 创建带大小/时间轮转的 lumberjack writer。
func newRollingWriter(dir, filename string, cfg Config) *lumberjack.Logger {
	return &lumberjack.Logger{
		Filename:   filepath.Join(dir, filename),
		MaxSize:    orDefault(cfg.MaxSize, defaultMaxSize),
		MaxBackups: orDefault(cfg.MaxBackups, defaultMaxBackups),
		MaxAge:     orDefault(cfg.MaxAge, defaultMaxAge),
		Compress:   cfg.Compress,
		LocalTime:  true,
	}
}

// orDefault 返回 >0 的 v，否则返回 def。
func orDefault(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// resolveLogDir 解析日志目录：非空直用，否则本地兜底 ./logs。
func resolveLogDir(dir string) string {
	if dir = strings.TrimSpace(dir); dir == "" {
		return "./logs"
	}
	return dir
}

// Close 关闭所有日志文件句柄，供应用优雅关闭时调用。
// 调用后不应再写日志；重复调用安全（lumberjack.Close 可重入）。
func Close() {
	ensureInitialized()
	for _, c := range inst.closers {
		_ = c.Close()
	}
}

// Debug 记录调试级别日志，写入 info.log。仅当 Config.Debug=true 时输出。
func Debug(tag string, format string, args ...interface{}) {
	ensureInitialized()
	if !inst.debugOn {
		return
	}
	inst.infoLogger.Println(formatLine("DEBUG", tag, callerInfo(), format, args...))
}

// Info 记录信息级别日志，写入 info.log。
func Info(tag string, format string, args ...interface{}) {
	ensureInitialized()
	inst.infoLogger.Println(formatLine("INFO", tag, callerInfo(), format, args...))
}

// Warn 记录警告级别日志，双写 error.log 与 stderr。
func Warn(tag string, format string, args ...interface{}) {
	ensureInitialized()
	inst.errorLogger.Println(formatLine("WARN", tag, callerInfo(), format, args...))
}

// Error 记录错误级别日志，双写 error.log 与 stderr。
func Error(tag string, format string, args ...interface{}) {
	ensureInitialized()
	inst.errorLogger.Println(formatLine("ERROR", tag, callerInfo(), format, args...))
}

// formatLine 格式化日志行。
//
// 输出格式：
//
//	2026-06-24 10:30:00.123 [INFO] [Retrieve] caller=fusion.go:42 kb_id=1 query="..."
//
// tag 若调用方已带方括号会被归一化去除，避免出现 [[Parse]] 双层方括号。
func formatLine(level, tag, caller, format string, args ...interface{}) string {
	ts := time.Now().Format("2006-01-02 15:04:05.000")
	body := fmt.Sprintf(format, args...)
	cleanTag := strings.Trim(tag, "[]")
	return fmt.Sprintf("%s [%s] [%s] caller=%s %s", ts, level, cleanTag, caller, body)
}

// callerInfo 返回调用公开日志函数（Info/Warn/Error/Debug）的业务代码位置。
// 必须在这些公开函数中直接调用，不可多包一层中间函数，否则栈帧偏移失效。
//
// 栈帧：0=callerInfo, 1=公开日志函数, 2=业务代码。
func callerInfo() string {
	const skip = 2
	_, file, line, ok := runtime.Caller(skip)
	if !ok {
		return "?"
	}
	return fmt.Sprintf("%s:%d", filepath.Base(file), line)
}
