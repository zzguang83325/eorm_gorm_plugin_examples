package main

import (
	"fmt"
	"time"

	"github.com/zzguang83325/eorm"
	"github.com/zzguang83325/eorm/plugin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// User 定义一个标准的 GORM 模型
type User struct {
	ID      int64  `gorm:"primaryKey;autoIncrement"`
	Name    string `gorm:"size:255"`
	Address string `gorm:"size:255"`
	Status  int    `gorm:"default:1"`
}

// TableName 指定表名
func (User) TableName() string {
	return "demo"
}

func main() {
	// 数据库连接
	dsn := "user=postgres password=123456 host=127.0.0.1 port=5432 dbname=test sslmode=disable search_path=test"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info), // 开启详细 SQL 日志
	})
	if err != nil {
		panic("数据库连接失败: " + err.Error())
	}

	sqlDB, _ := db.DB()
	if sqlDB != nil {
		defer sqlDB.Close()
		sqlDB.SetMaxOpenConns(50)
		sqlDB.SetMaxIdleConns(20)
		sqlDB.SetConnMaxLifetime(time.Hour)

	}

	// 1.  在gorm上 , 注册 eorm 插件, 使gorm能够直接使用 eorm的 Record 进行数据的增删改查操作
	fmt.Println(">>>> [Step 1] 注册 eorm 插件 <<<<")
	db.Use(&plugin.EormGormPlugin{})
	eorm.SetDebugMode(true) // 开启eorm的sql日志
	// 2. 测试 GORM 标准 Struct 操作 (验证插件不影响原有功能)
	testGormStruct(db)

	// 3. 测试 eorm.Record 操作 (无 Struct 模式)
	testEormRecord(db)

	// 4. 测试 GORM + eorm 混合事务 (共享事务上下文)
	testMixedTransactions(db)

	// 5. 测试纯粹的 eorm CRUD (不经过 GORM 插件)
	testPureEormCRUD()

	fmt.Println("\n>>>> 所有测试完成 <<<<")
}

func testGormStruct(db *gorm.DB) {
	fmt.Println("\n>>>> [Step 2] GORM 标准 Struct 测试 <<<<")

	// 插入
	user := User{Name: "GORM_Struct_User", Address: "Beijing", Status: 1}
	if err := db.Create(&user).Error; err != nil {
		fmt.Printf("❌ GORM Struct Create 失败: %v\n", err)
	} else {
		fmt.Printf("✅ GORM Struct Create 成功, ID: %d\n", user.ID)
	}

	// 查询
	var foundUser User
	if err := db.First(&foundUser, user.ID).Error; err != nil {
		fmt.Printf("❌ GORM Struct Find 失败: %v\n", err)
	} else {
		fmt.Printf("✅ GORM Struct Find 成功: %+v\n", foundUser)
	}

	// 更新
	db.Model(&foundUser).Update("Name", "GORM_Struct_Updated")
	fmt.Printf("✅ GORM Struct Update 成功, New Name: %s\n", foundUser.Name)

	// 删除
	db.Delete(&foundUser)
	fmt.Println("✅ GORM Struct Delete 成功")
}

func testEormRecord(db *gorm.DB) {
	fmt.Println("\n>>>> [Step 3] eorm.Record 无 Struct 测试 <<<<")

	// 1. 插入 Record
	rec := eorm.NewRecord().
		Set("name", "Eorm_Record_User").
		Set("address", "Shanghai").
		Set("status", 2)

	if err := db.Table("demo").Create(rec).Error; err != nil {
		fmt.Printf("❌ Record Create 失败: %v\n", err)
	} else {
		fmt.Printf("✅ Record Create 成功, ID: %d\n", rec.Int64("id"))
	}

	// 2. 查询 Record (单条)
	var singleRec *eorm.Record
	if err := db.Table("demo").Where("id = ?", rec.Int64("id")).Limit(1).Find(&singleRec).Error; err != nil {
		fmt.Printf("❌ Record First 失败: %v\n", err)
	} else {
		if singleRec == nil {
			fmt.Println("❌ Record First 失败: 未找到记录")
		} else {
			fmt.Printf("✅ Record First 成功: %s\n", singleRec.ToJson())
		}
	}

	// 3. 批量查询
	var records []*eorm.Record
	db.Table("demo").Limit(2).Find(&records)
	fmt.Printf("✅ Record Find (Batch) 成功, 获取数量: %d\n", len(records))

	// 4. 更新 Record
	singleRec.Set("name", "Eorm_Record_Updated")
	if err := db.Table("demo").Save(singleRec).Error; err != nil {
		fmt.Printf("❌ Record Save 失败: %v\n", err)
	} else {
		fmt.Printf("✅ Record Save 成功\n")
	}

	// 5. 删除 Record
	db.Table("demo").Delete(singleRec)
	fmt.Println("✅ Record Delete 成功")
}

func testMixedTransactions(db *gorm.DB) {
	fmt.Println("\n>>>> [Step 4] GORM + eorm 混合事务测试 <<<<")

	err := db.Transaction(func(tx *gorm.DB) error {
		// 1. 使用 Struct 插入
		u := User{Name: "Mixed_TX_Struct", Status: 5}
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		fmt.Printf("   [TX] Struct 插入成功, ID: %d\n", u.ID)

		// 2. 使用 Record 更新 (在同一个事务内)
		rec := eorm.NewRecord().Set("id", u.ID).Set("name", "Mixed_TX_Record_Updated")
		if err := tx.Table("demo").Save(rec).Error; err != nil {
			return err
		}
		fmt.Println("   [TX] Record 更新成功")

		// 验证事务内的可见性
		var check User
		tx.First(&check, u.ID)
		fmt.Printf("   [TX] 事务内查询验证: %s\n", check.Name)

		return nil // 提交
	})

	if err != nil {
		fmt.Printf("❌ 混合事务失败: %v\n", err)
	} else {
		fmt.Println("✅ 混合事务成功提交")
	}
}

func testPureEormCRUD() {
	fmt.Println("\n>>>> [Step 5] 纯粹的 eorm CRUD 测试 (直接调用 eorm API) <<<<")

	table := "demo"

	// 1. 插入
	rec := eorm.NewRecord().
		Set("name", "Pure_Eorm_User").
		Set("address", "Hangzhou").
		Set("status", 3)

	_, err := eorm.SaveRecord(table, rec)
	if err != nil {
		fmt.Printf("❌ eorm.SaveRecord 失败: %v\n", err)
		return
	}
	id := rec.Int64("id")
	fmt.Printf("   [eorm] 插入成功, ID: %d\n", id)

	// 2. 查询
	found, err := eorm.Table(table).Where("id = ?", id).FindFirst()
	if err != nil {
		fmt.Printf("❌ eorm 查询失败: %v\n", err)
	} else if found == nil {
		fmt.Println("❌ eorm 查询失败: 未找到记录")
	} else {
		fmt.Printf("   [eorm] 查询成功: %s\n", found.ToJson())
	}

	// 3. 更新
	found.Set("name", "Pure_Eorm_Updated")
	affected, err := eorm.UpdateRecord(table, found)
	if err != nil {
		fmt.Printf("❌ eorm.UpdateRecord 失败: %v\n", err)
	} else {
		fmt.Printf("   [eorm] 更新成功, 影响行数: %d\n", affected)
	}

	// 4. 删除
	affected, err = eorm.DeleteRecord(table, found)
	if err != nil {
		fmt.Printf("❌ eorm.DeleteRecord 失败: %v\n", err)
	} else {
		fmt.Printf("   [eorm] 删除成功, 影响行数: %d\n", affected)
	}
}
