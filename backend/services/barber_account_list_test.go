package services

import (
	"base-backend/database"
	"base-backend/models"
	"strings"
	"testing"
)

// TestListAccounts 账户检索（openspec/changes/barber-relation-select）：
// 必须能用「账户称呼 / 手机号片段 / 成员姓名」三种线索找到同一个账户，
// 且列表项带得出成员数与成员姓名，手机号不得明文出现。
func TestListAccounts(t *testing.T) {
	setupBarberTestDB(t)

	wang, wangOwner := mustCreateAccount(t, "13800006001", "王大锤")
	if _, _, err := CreateMember(CreateMemberInput{
		AccountID: wang.ID, Name: "王小雨", Relation: models.MemberRelationSpouse, OperatorID: 1,
	}); err != nil {
		t.Fatalf("新增家庭成员失败: %v", err)
	}
	// 账户称呼留空，验证列表按首位成员姓名兜底
	if err := database.DB.Model(&models.BarberAccount{}).
		Where("id = ?", wang.ID).Update("title", "").Error; err != nil {
		t.Fatalf("清空账户称呼失败: %v", err)
	}
	li, _ := mustCreateAccount(t, "13900006002", "李四")
	if err := database.DB.Model(&models.BarberAccount{}).
		Where("id = ?", li.ID).Update("title", "李家").Error; err != nil {
		t.Fatalf("设置账户称呼失败: %v", err)
	}

	// 1) 按成员姓名命中（王大锤是户主，王小雨是新增成员）
	list, total, err := ListAccounts(AccountListFilter{Keyword: "王小雨", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("按成员姓名检索失败: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("按成员姓名应命中 1 个账户，实际 total=%d len=%d", total, len(list))
	}
	if list[0].ID != wang.ID {
		t.Fatalf("命中账户错误：期望 %d，实际 %d", wang.ID, list[0].ID)
	}
	if list[0].MemberCount != 2 {
		t.Fatalf("成员数应为 2，实际 %d", list[0].MemberCount)
	}
	if len(list[0].MemberNames) != 2 {
		t.Fatalf("应返回 2 个成员姓名，实际 %v", list[0].MemberNames)
	}
	if list[0].Title != wangOwner.Name {
		t.Fatalf("称呼为空时应兜底首位成员姓名，期望 %q，实际 %q", wangOwner.Name, list[0].Title)
	}
	if strings.Contains(list[0].PhoneMasked, "13800006001") {
		t.Fatalf("手机号不得明文返回：%q", list[0].PhoneMasked)
	}
	if list[0].PhoneMasked != "138****6001" {
		t.Fatalf("手机号脱敏格式错误：%q", list[0].PhoneMasked)
	}

	// 2) 按手机号片段命中
	list, total, err = ListAccounts(AccountListFilter{Keyword: "6002", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("按手机号检索失败: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].ID != li.ID {
		t.Fatalf("按手机号片段应命中李家，实际 total=%d list=%+v", total, list)
	}

	// 3) 按账户称呼命中
	list, _, err = ListAccounts(AccountListFilter{Keyword: "李家", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("按称呼检索失败: %v", err)
	}
	if len(list) != 1 || list[0].ID != li.ID {
		t.Fatalf("按称呼应命中李家，实际 %+v", list)
	}

	// 4) 无命中返回空列表而非报错
	list, total, err = ListAccounts(AccountListFilter{Keyword: "不存在的关键词", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("无命中不应报错: %v", err)
	}
	if total != 0 || len(list) != 0 {
		t.Fatalf("无命中应为空，实际 total=%d len=%d", total, len(list))
	}

	// 5) 空关键词返回全部，分页正确
	page1, total, err := ListAccounts(AccountListFilter{Keyword: "", Page: 1, PageSize: 1})
	if err != nil {
		t.Fatalf("空关键词检索失败: %v", err)
	}
	if total != 2 || len(page1) != 1 {
		t.Fatalf("空关键词应按页大小返回，实际 total=%d len=%d", total, len(page1))
	}
	page2, _, err := ListAccounts(AccountListFilter{Keyword: "", Page: 2, PageSize: 1})
	if err != nil {
		t.Fatalf("第二页检索失败: %v", err)
	}
	if len(page2) != 1 || page2[0].ID == page1[0].ID {
		t.Fatalf("第二页应返回另一条账户，实际 page1=%d page2=%+v", page1[0].ID, page2)
	}
}
