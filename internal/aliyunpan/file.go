package aliyunpan

import (
	"net/url"
	"path"
	"strings"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

type filePage struct {
	Target struct {
		DriveID  string `json:"driveId"`
		Path     string `json:"path"`
		IsFolder *bool  `json:"isFolder"`
	} `json:"target"`
	Files []struct {
		FileID    string `json:"fileId"`
		Name      string `json:"fileName"`
		Path      string `json:"path"`
		IsFolder  *bool  `json:"isFolder"`
		Size      int64  `json:"fileSize"`
		UpdatedAt string `json:"updatedAt"`
	} `json:"files"`
	NextMarker string `json:"nextMarker"`
}

type file struct {
	Index     int    `json:"index"`
	FileID    string `json:"file_id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsFolder  bool   `json:"is_folder"`
	Size      int64  `json:"size"`
	UpdatedAt string `json:"updated_at"`
}

// 同一个命令的分页查询、批量操作和回读都使用首次查询确定的网盘。
type drive struct {
	client *api.Client
	id     string
}

// 写操作通过完整路径定位条目，并使用同一网盘回读结果。
func (d *drive) filesByPath(dir string) (map[string]file, error) {
	entries, err := d.listFiles(dir)
	if err != nil {
		return nil, err
	}
	if d.id == "" {
		return nil, cli.Errorf("invalid_response", "文件列表缺少网盘 ID")
	}
	files := make(map[string]file, len(entries))
	for _, f := range entries {
		if _, exists := files[f.Path]; exists || path.Dir(f.Path) != dir || path.Base(f.Path) != f.Name {
			return nil, cli.Errorf("invalid_response", "文件列表存在重复或不匹配的路径")
		}
		files[f.Path] = f
	}
	return files, nil
}

func (d *drive) listFiles(dir string) ([]file, error) {
	query := url.Values{"path": {dir}}
	expected := path.Join("/", strings.ReplaceAll(dir, `\`, "/"))
	files := []file{}
	seen := make(map[string]bool)
	for {
		if d.id != "" {
			query.Set("driveId", d.id)
		}
		var page filePage
		if err := get(d.client, "files", query, &page); err != nil {
			return nil, err
		}
		if page.Target.IsFolder == nil || page.Files == nil {
			return nil, cli.Errorf("invalid_response", "阿里云盘文件列表响应格式错误")
		}
		if !*page.Target.IsFolder {
			return nil, cli.Errorf("invalid_argument", "--path 指向文件，请指定目录")
		}
		if (d.id != "" || len(seen) != 0) && page.Target.DriveID != d.id {
			return nil, cli.Errorf("invalid_response", "文件列表返回的网盘与请求不一致")
		}
		if page.Target.Path != "" && page.Target.Path != expected {
			return nil, cli.Errorf("invalid_response", "文件列表返回的目录与请求不一致")
		}
		d.id = page.Target.DriveID
		for _, f := range page.Files {
			if f.FileID == "" || f.Name == "" || f.Path == "" || f.IsFolder == nil {
				return nil, cli.Errorf("invalid_response", "阿里云盘文件条目格式错误")
			}
			files = append(files, file{
				Index:  len(files) + 1,
				FileID: f.FileID, Name: f.Name, Path: f.Path,
				IsFolder: *f.IsFolder, Size: f.Size, UpdatedAt: f.UpdatedAt,
			})
		}
		if page.NextMarker == "" {
			return files, nil
		}
		if seen[page.NextMarker] {
			return nil, cli.Errorf("invalid_response", "阿里云盘文件列表返回了重复的分页标记")
		}
		seen[page.NextMarker] = true
		query.Set("marker", page.NextMarker)
	}
}
