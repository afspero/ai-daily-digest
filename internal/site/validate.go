package site

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"daily-digest/internal/model"
)

// ValidateSite 校验静态站产物完整性、URL 合法性、防幻觉证据引用与 Atom XML 合法性。
func ValidateSite(siteDir string) error {
	required := []string{
		"index.html",
		"themes.css",
		"style.css",
		"app.js",
		filepath.Join("data", "manifest.json"),
		filepath.Join("data", "site_meta.json"),
		filepath.Join("data", "search.json"),
		filepath.Join("feed", "atom.xml"),
	}
	var errs []string
	for _, rel := range required {
		if _, err := os.Stat(filepath.Join(siteDir, rel)); err != nil {
			errs = append(errs, "缺少必要文件: "+rel)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("站点校验失败:\n- %s", strings.Join(errs, "\n- "))
	}

	rawManifest, err := os.ReadFile(filepath.Join(siteDir, "data", "manifest.json"))
	if err != nil {
		return err
	}
	var m manifestPayload
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		return fmt.Errorf("manifest.json JSON 解析失败: %w", err)
	}
	for _, dm := range m.Days {
		dayPath := filepath.Join(siteDir, "data", "daily", dm.Date+".json")
		rawDay, err := os.ReadFile(dayPath)
		if err != nil {
			errs = append(errs, fmt.Sprintf("缺少单日账本 %s", dm.Date))
			continue
		}
		var d model.DailyDigest
		if err := json.Unmarshal(rawDay, &d); err != nil {
			errs = append(errs, fmt.Sprintf("%s.json 解析失败: %v", dm.Date, err))
			continue
		}

		paperIDs := make(map[string]bool, len(d.Papers))
		for _, p := range d.Papers {
			paperIDs[p.ID] = true
			if !strings.HasPrefix(p.PrimaryURL, "http://") && !strings.HasPrefix(p.PrimaryURL, "https://") {
				errs = append(errs, fmt.Sprintf("%s 论文 %s 缺少合法 URL: %s", dm.Date, p.ID, p.PrimaryURL))
			}
		}
		for _, tr := range d.PaperTrends {
			for _, eid := range tr.EvidenceIDs {
				if !paperIDs[eid] {
					errs = append(errs, fmt.Sprintf("%s 论文趋势引用了不存在的 ID: %s", dm.Date, eid))
				}
			}
		}

		indIDs := make(map[string]bool, len(d.IndustryItems))
		for _, it := range d.IndustryItems {
			indIDs[it.ID] = true
			if !strings.HasPrefix(it.PrimaryURL, "http://") && !strings.HasPrefix(it.PrimaryURL, "https://") {
				errs = append(errs, fmt.Sprintf("%s 行业条目 %s 缺少合法 URL: %s", dm.Date, it.ID, it.PrimaryURL))
			}
		}
		for _, ins := range d.IndustryInsights {
			for _, eid := range ins.EvidenceIDs {
				if !indIDs[eid] {
					errs = append(errs, fmt.Sprintf("%s 行业趋势引用了不存在的 ID: %s", dm.Date, eid))
				}
			}
		}
	}

	rawAtom, err := os.ReadFile(filepath.Join(siteDir, "feed", "atom.xml"))
	if err != nil {
		return err
	}
	var xmlCheck any
	if err := xml.Unmarshal(rawAtom, &xmlCheck); err != nil {
		errs = append(errs, fmt.Sprintf("atom.xml XML 语法错误: %v", err))
	}

	if len(errs) > 0 {
		return fmt.Errorf("站点校验失败:\n- %s", strings.Join(errs, "\n- "))
	}
	return nil
}
