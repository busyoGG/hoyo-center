package shader

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/launch"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func xdg(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, fallback)
}
func DriverIdentity(ctx context.Context) (string, error) {
	c, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	b, e := exec.CommandContext(c, "vulkaninfo", "--summary").Output()
	if e != nil {
		return "", fmt.Errorf("读取 GPU／驱动信息：%w", e)
	}
	var block []string
	for _, part := range strings.Split(string(b), "GPU") {
		if !strings.Contains(part, "AMD Radeon RX 7900 XT") || !strings.Contains(part, "DRIVER_ID_MESA_RADV") {
			continue
		}
		for _, l := range strings.Split(part, "\n") {
			l = strings.TrimSpace(l)
			for _, k := range []string{"vendorID", "deviceID", "deviceName", "driverID", "driverInfo", "driverVersion", "deviceUUID", "driverUUID"} {
				if strings.HasPrefix(l, k+" ") {
					block = append(block, l)
				}
			}
		}
	}
	if len(block) == 0 {
		return "", fmt.Errorf("当前任务仅验证了 RX 7900 XT＋Mesa RADV，未对其他设备启用")
	}
	return strings.Join(block, "\n"), nil
}

// CLI runs before GUI initialization and never changes a launch profile.
func CLI(ctx context.Context, args []string, output io.Writer) error {
	flags := flag.NewFlagSet("shader-prewarm", flag.ContinueOnError)
	flags.SetOutput(output)
	var o Options
	var profileID, profiles, inventoryRoot, resume, check, checkArchive string
	flags.StringVar(&checkArchive, "check-archive", "", "只读核对归档哈希及真实阶段，不启动任务或检测驱动")
	flags.StringVar(&check, "check-library", "", "只读检查已发布库的当前身份与文件完整性")
	flags.StringVar(&resume, "resume-verification", "", "恢复已完整冷编译但未发布的任务")
	flags.StringVar(&inventoryRoot, "inventory", "", "校验DXBC目录并生成普通阶段任务清单；不启动预热")
	flags.StringVar(&o.SeedLibrary, "seed-library", "", "从同身份已验证 DX11 库增量编译扩展归档；最终仍整库复验")
	flags.StringVar(&o.Game, "game", "hk4e", "游戏 ID：hk4e／bh3／hkrpg／hyg；nap 按归档选择 DX11／DX12 后端")
	flags.StringVar(&o.Archive, "archive", "", "已验证的阶段归档目录（pre-raster-chains.txt＋DXBC）")
	flags.StringVar(&o.Probe, "probe", "", "Windows 探针：D3D11 compile_pairs／nap compile_compute")
	flags.StringVar(&o.GameVersion, "game-version", "", "归档对应的游戏版本")
	flags.StringVar(&profileID, "profile", "", "所选游戏的兼容层方案 ID；留空使用默认方案")
	flags.StringVar(&profiles, "profiles", launch.ProfilePath(), "启动方案文件（只读）")
	flags.StringVar(&o.CacheRoot, "cache-root", filepath.Join(xdg("XDG_CACHE_HOME", ".cache"), "hoyo_center/shaders"), "驱动缓存目录")
	flags.StringVar(&o.DataRoot, "data-root", filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "hoyo-center/shaders"), "可复用 DXBC 归档目录")
	if e := flags.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return nil
		}
		return e
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("未知参数")
	}
	if checkArchive != "" {
		result, e := CheckArchive(checkArchive)
		if e != nil {
			return e
		}
		return json.NewEncoder(output).Encode(result)
	}
	if inventoryRoot != "" {
		inv, e := BuildInventory(inventoryRoot)
		if e != nil {
			return e
		}
		return json.NewEncoder(output).Encode(inv)
	}
	if o.Archive == "" || o.Probe == "" || o.GameVersion == "" {
		return fmt.Errorf("需要 --archive、--probe、--game-version；当前支持已提取的普通阶段和配对阶段归档")
	}
	s, e := launch.LoadProfiles(profiles)
	if e != nil {
		return e
	}
	p := s.DefaultFor(o.Game)
	if profileID != "" {
		p = nil
		for _, v := range s.ForGame(o.Game) {
			if v.ID == profileID {
				x := v
				p = &x
				break
			}
		}
	}
	if p == nil || p.Method.Kind != "compatibility" || p.Method.Runner != launch.Proton {
		return fmt.Errorf("请选择该游戏的 Proton 兼容层方案；脚本／Wine 方案暂未接入预热")
	}
	o.Tool = p.Method.Tool
	if o.Driver, e = DriverIdentity(ctx); e != nil {
		return e
	}
	var result Result
	report := func(p Progress) { fmt.Fprintf(output, "%s %d/%d\n", p.Phase, p.Done, p.Total) }
	if check != "" && resume != "" {
		return fmt.Errorf("检查库与恢复任务不可同时使用")
	}
	if check != "" {
		_, identity, _, _, err := normalize(o)
		if err != nil {
			return err
		}
		result, e = CheckPublished(check, identity)
	} else if resume != "" {
		result, e = ResumeVerification(ctx, resume, o, report)
	} else {
		result, e = Run(ctx, o, report)
	}
	if result.Directory != "" {
		_ = json.NewEncoder(output).Encode(result)
	}
	return e
}
