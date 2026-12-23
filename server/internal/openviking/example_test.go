package openviking_test

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/shensiying/hok_viking_bot/server/internal/openviking"
)

// ExampleFixedRetriever_topHit 展示无需地址或凭据即可命中 D 的统一测试数据。
func ExampleFixedRetriever_topHit() {
	r, err := openviking.NewFixedRetriever(openviking.FixedOptions{})
	if err != nil {
		fmt.Println("init error:", err)
		return
	}
	evidences, err := r.Search(context.Background(), openviking.SearchRequest{
		Query:       "李白",
		GameVersion: "TEST_VERSION",
		TopK:        3,
	})
	if err != nil {
		fmt.Println("search error:", err)
		return
	}
	top := evidences[0]
	fmt.Printf("%s | %s | %s | rev=%d | type=%s | score=%.1f\n",
		top.KnowledgeID, top.Title, top.GameVersion, top.Revision, top.Type, top.Score)
	// Output:
	// k001 | 测试用：李白英雄玩法 | TEST_VERSION | rev=1 | type=hero | score=2.0
}

// ExampleFixedRetriever_empty 展示未命中是正常结果：返回非 nil 空切片，JSON 为 []。
func ExampleFixedRetriever_empty() {
	r, err := openviking.NewFixedRetriever(openviking.FixedOptions{})
	if err != nil {
		fmt.Println("init error:", err)
		return
	}
	evidences, err := r.Search(context.Background(), openviking.SearchRequest{Query: "不存在的知识"})
	if err != nil {
		fmt.Println("search error:", err)
		return
	}
	encoded, err := json.Marshal(evidences)
	if err != nil {
		fmt.Println("encode error:", err)
		return
	}
	fmt.Printf("len=%d json=%s\n", len(evidences), encoded)
	// Output:
	// len=0 json=[]
}
