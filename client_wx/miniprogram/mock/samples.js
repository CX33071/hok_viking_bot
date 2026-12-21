// 由 scripts/sync.js 生成，请修改源 JSON。
module.exports = {
  "answer": {
    "trace_id": "demo-first",
    "data": {
      "session_id": "s001",
      "answer_id": "a001",
      "conclusion": "等队友能跟上时再进场。",
      "suggestions": [
        "先看队友的位置。",
        "队友还在赶路时，先等他们靠近。"
      ],
      "risks": [
        "独自进场可能与队友脱节。"
      ],
      "citations": [
        {
          "knowledge_id": "k001",
          "title": "英雄甲团战示例（测试）"
        }
      ]
    }
  },
  "follow-up": {
    "trace_id": "demo-follow-up",
    "data": {
      "session_id": "s001",
      "answer_id": "a002",
      "conclusion": "现有资料不足以判断落后时的进场时机。你们是在守塔，还是在争夺资源？",
      "suggestions": [],
      "risks": [],
      "citations": []
    }
  },
  "error": {
    "trace_id": "demo-error",
    "error": {
      "code": "upstream_timeout",
      "message": "请求失败，请重试"
    }
  }
}
