package aliyunpan

import (
	"net/url"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

type filePage struct {
	Target struct {
		DriveID  string `json:"driveId"`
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

func listFiles(c *api.Client, path string) ([]file, error) {
	query := url.Values{"path": {path}}
	files := []file{}
	seen := make(map[string]bool)
	for {
		var page filePage
		if err := get(c, "files", query, &page); err != nil {
			return nil, err
		}
		if page.Target.IsFolder == nil || page.Files == nil {
			return nil, cli.Errorf("invalid_response", "阿里云盘文件列表响应格式错误")
		}
		if !*page.Target.IsFolder {
			return nil, cli.Errorf("invalid_argument", "--path 指向文件，请指定目录")
		}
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
		// 翻页期间服务端的当前网盘可能被切换。
		if page.Target.DriveID != "" {
			query.Set("driveId", page.Target.DriveID)
		}
	}
}
