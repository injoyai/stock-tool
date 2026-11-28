package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/injoyai/bar"
	"github.com/injoyai/conv"
	"github.com/injoyai/conv/cfg"
	"github.com/injoyai/goutil/oss"
	"github.com/injoyai/goutil/oss/compress/zip"
	"github.com/injoyai/goutil/other/csv"
	"github.com/injoyai/logs"
	"github.com/injoyai/tdx"
	"github.com/robfig/cron/v3"
)

const (
	DefaultRetry = 3
)

var (
	Clients     = cfg.GetInt("clients", 4)
	Coroutines  = cfg.GetInt("coroutines", 10)
	DatabaseDir = cfg.GetString("database", "./data/database")
	ExportDir   = cfg.GetString("export", "./data/output/export")
	UploadDir   = cfg.GetString("upload", "./data/output/upload")
	Spec        = cfg.GetString("spec", "0 10 15 * * *")
	Codes       = cfg.GetStrings("codes")
	Startup     = cfg.GetBool("startup")
)

func init() {
	logs.SetFormatter(logs.TimeFormatter)
	logs.Info("版本:", "v0.4.1")
	logs.Info("说明:", "每天只拉取当天数据,不存数据库")
	logs.Info("任务规则:", Spec)
	logs.Info("立马执行:", Startup)
	logs.Info("连接数量:", Clients)
	logs.Info("协程数量:", Coroutines)
	fmt.Println("=====================================================")
	os.MkdirAll(DatabaseDir, 0755)
	os.MkdirAll(ExportDir, 0755)
	os.MkdirAll(UploadDir, 0755)
}

func main() {
	m, err := tdx.NewManage(&tdx.ManageConfig{
		Number:          Clients,
		CodesFilename:   filepath.Join(DatabaseDir, "codes.db"),
		WorkdayFileName: filepath.Join(DatabaseDir, "workday.db"),
	})
	logs.PanicErr(err)

	t := cron.New(cron.WithSeconds())
	t.AddFunc(Spec, func() {
		if !m.Workday.TodayIs() {
			logs.Error("今天不是工作日")
			return
		}
		run(m, Codes)
	})
	if Startup {
		run(m, Codes)
	}
	t.Run()
}

func run(m *tdx.Manage, codes []string) {
	codes = GetCodes(m, codes)
	logs.PrintErr(exportThisDay(m, codes))
}

func exportThisDay(m *tdx.Manage, codes []string) error {

	logs.Info("[导出] 今日数据...")

	now := time.Now()
	day := now.Format("20060102")
	year := conv.String(now.Year())
	os.MkdirAll(filepath.Join(ExportDir,  day), 0755)
	os.MkdirAll(filepath.Join(UploadDir, year), 0755)

	b := bar.NewCoroutine(len(codes), Coroutines,
		bar.WithPrefix("[xx000000]"),
		bar.WithFlush(),
	)
	defer b.Close()

	for i := range codes {
		code := codes[i]
		b.Go(func() {

			b.SetPrefix("[" + code + "]")
			b.Flush()

			//拉取当天数据,失败会重试
			trades, err := pullToday(m, code)
			if err != nil {
				b.Logf("[ERR] [%s] %s\n", code, err)
				b.Flush()
				return
			}

			//导出
			output := filepath.Join(ExportDir, day, code+".csv")
			if err = save(trades, output); err != nil {
				b.Logf("[ERR] [%s] %s\n", code, err)
				b.Flush()
				return
			}

		})
	}

	b.Wait()

	//压缩
	logs.Info("[导出] 今日数据压缩...")
	zipFilename := filepath.Join(ExportDir, day+".zip")
	err := zip.Encode(
		filepath.Join(ExportDir,  day),
		zipFilename,
	)
	if err != nil {
		return err
	}

	//重命名
	logs.Info("[导出] 今日数据重命名...")
	<-time.After(time.Second * 5)
	err = os.Rename(zipFilename, filepath.Join(UploadDir, year,  day+".zip"))
	if err != nil {
		return err
	}

	logs.Info("[导出] 今日数据完成...")

	return nil
}

func save(ts []*Trade, output string) error {
	data := [][]any{
		{"时间", "价格(元)", "成交量(手)", "方向(0买,1卖,2中性)"},
	}
	for _, v := range ts {
		t := ToTime(v.Date, v.Time)
		data = append(data, []any{
			t.Format(time.DateTime),
			v.Price.Float64(),
			v.Volume,
			v.Status,
		})
	}
	buf, err := csv.Export(data)
	if err != nil {
		return err
	}
	return oss.New(output, buf)
}
