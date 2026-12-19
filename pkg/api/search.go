// Package api 实现网易云音乐的核心解析功能
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/cybaka520/AMLLHub-Music-API/pkg/client"
	"github.com/cybaka520/AMLLHub-Music-API/pkg/models"
	"github.com/cybaka520/AMLLHub-Music-API/pkg/utils"
)

// SearchAPI 音乐搜索API
type SearchAPI struct {
	httpClient *client.HTTPClient
}

// NewSearchAPI 创建搜索API实例
func NewSearchAPI(httpClient *client.HTTPClient) *SearchAPI {
	return &SearchAPI{httpClient: httpClient}
}

// Search 搜索音乐
func (s *SearchAPI) Search(ctx context.Context, keywords string, limit int) (*models.SearchResponse, error) {
	// 参数验证
	if keywords == "" {
		return nil, models.NewAPIError(400, "请提供歌曲名称")
	}
	limit = clamp(limit, 1, 100)

	// 原 /api/search/song/list/page 接口已不可用（无论关键词、参数、是否带 cookie
	// 都固定返回 {"code":400,"message":"搜索结果空，请稍后重试"}），改用 cloudsearch/pc。
	reqURL := fmt.Sprintf(
		"https://interface3.music.163.com/api/cloudsearch/pc?s=%s&type=1&limit=%d&offset=0",
		url.QueryEscape(keywords), limit,
	)

	// 发送请求（PostForm 会带上 token 里的 cookie，接口本身不强制登录态）
	body, err := s.httpClient.PostForm(ctx, reqURL, url.Values{}, nil)
	if err != nil {
		return nil, fmt.Errorf("搜索请求失败: %w", err)
	}

	// 解析原始响应
	var raw searchRawResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("解析搜索响应失败: %w", err)
	}

	// 构建格式化响应
	return s.formatResponse(&raw), nil
}

// searchRawResponse 搜索API原始响应结构（cloudsearch/pc）
type searchRawResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Result  struct {
		Songs     []searchSong `json:"songs"`
		SongCount int          `json:"songCount"`
	} `json:"result"`
}

// searchSong cloudsearch/pc 返回的单曲结构
type searchSong struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Fee         int     `json:"fee"`
	Pop         float64 `json:"pop"`
	Dt          int64   `json:"dt"`
	PublishTime int64   `json:"publishTime"`
	Al          struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		PicURL string `json:"picUrl"`
	} `json:"al"`
	Ar []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"ar"`
	Alia []string `json:"alia"`
}

func (s *SearchAPI) formatResponse(raw *searchRawResponse) *models.SearchResponse {
	result := &models.SearchResponse{
		Code: raw.Code,
		Time: time.Now().Format("2006-01-02 15:04:05"),
	}

	// 上游业务错误：把 message 透传到 Error，便于调用方定位（不再只留一个 code）
	if raw.Code != 200 {
		result.Error = raw.Message
		if result.Error == "" {
			result.Error = fmt.Sprintf("上游返回 code=%d", raw.Code)
		}
		return result
	}

	for _, songData := range raw.Result.Songs {
		// 构建艺术家信息
		artists := make([]models.Artist, 0, len(songData.Ar))
		for _, ar := range songData.Ar {
			artists = append(artists, models.Artist{ID: ar.ID, Name: ar.Name})
		}

		// 构建专辑信息
		album := models.Album{
			ID:     songData.Al.ID,
			Name:   songData.Al.Name,
			PicURL: songData.Al.PicURL,
		}
		if songData.PublishTime > 0 {
			album.PublishTime = time.Unix(songData.PublishTime/1000, 0).Format("2006-01-02")
		}

		// 构建别名
		alias := ""
		if len(songData.Alia) > 0 {
			alias = songData.Alia[0]
		}

		// cloudsearch/pc 不返回收藏数，StarCount 恒为 0
		result.Data = append(result.Data, models.Song{
			ID:       songData.ID,
			Name:     songData.Name,
			Fee:      songData.Fee,
			Pop:      songData.Pop,
			PicURL:   songData.Al.PicURL,
			Artists:  artists,
			Album:    album,
			Duration: utils.FormatDuration(songData.Dt),
			Alias:    alias,
		})
	}

	return result
}

// clamp 限制数值范围
func clamp(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
