package main

import (
	"context"
	"log"
	"strconv"

	"cloud.google.com/go/vertexai/genai"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// ★あなたのプロジェクトID
const projectID = "my-curriculum-project-478105"
const location = "us-central1"

type User struct {
	gorm.Model
	Name        string `json:"name" gorm:"unique"`
	SoldCount   int    `json:"sold_count"`
	BoughtCount int    `json:"bought_count"`
}
type Item struct {
	gorm.Model
	Name        string `json:"name"`
	Description string `json:"description"`
	Sold        bool   `json:"sold"`
	SellerName  string `json:"seller_name"`
}
type Message struct {
	gorm.Model
	ItemID     int    `json:"item_id"`
	SenderName string `json:"sender_name"`
	Content    string `json:"content"`
}
type BuyRequest struct {
	BuyerName string `json:"buyer_name"`
}
type AIRequest struct {
	Prompt string `json:"prompt"`
}

var db *gorm.DB

func main() {
	var err error
	db, err = gorm.Open(sqlite.Open("test.db"), &gorm.Config{})
	if err != nil {
		log.Fatal("DB Error:", err)
	}
	db.AutoMigrate(&User{}, &Item{}, &Message{})

	r := gin.Default()
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "http://localhost:5173")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	r.POST("/login", func(c *gin.Context) {
		var req User
		if err := c.ShouldBindJSON(&req); err != nil { return }
		var user User
		db.Where("name = ?", req.Name).FirstOrCreate(&user, User{Name: req.Name})
		c.JSON(200, user)
	})
	r.GET("/items", func(c *gin.Context) {
		var items []Item
		db.Order("id desc").Find(&items)
		c.JSON(200, items)
	})
	r.POST("/items", func(c *gin.Context) {
		var newItem Item
		if err := c.ShouldBindJSON(&newItem); err != nil { return }
		db.Create(&newItem)
		c.JSON(200, newItem)
	})
	r.POST("/items/:id/buy", func(c *gin.Context) {
		id := c.Param("id")
		var req BuyRequest
		if err := c.ShouldBindJSON(&req); err != nil { return }
		db.Transaction(func(tx *gorm.DB) error {
			var item Item
			tx.First(&item, id)
			item.Sold = true
			tx.Save(&item)
			var seller, buyer User
			tx.Where("name = ?", item.SellerName).First(&seller)
			seller.SoldCount++
			tx.Save(&seller)
			tx.Where("name = ?", req.BuyerName).First(&buyer)
			buyer.BoughtCount++
			tx.Save(&buyer)
			return nil
		})
		c.JSON(200, gin.H{"message": "OK"})
	})
	r.GET("/items/:id/messages", func(c *gin.Context) {
		var msgs []Message
		db.Where("item_id = ?", c.Param("id")).Find(&msgs)
		c.JSON(200, msgs)
	})
	r.POST("/items/:id/messages", func(c *gin.Context) {
		var msg Message
		c.ShouldBindJSON(&msg)
		msg.ItemID, _ = strconv.Atoi(c.Param("id"))
		db.Create(&msg)
		c.JSON(200, msg)
	})

	r.POST("/generate", func(c *gin.Context) {
		var req AIRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(400, gin.H{"error": "Prompt required"})
			return
		}
		ctx := context.Background()
		client, err := genai.NewClient(ctx, projectID, location)
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		defer client.Close()
        gemini := client.GenerativeModel("gemini-1.5-flash")
		resp, err := gemini.GenerateContent(ctx, genai.Text(req.Prompt))
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		if len(resp.Candidates) > 0 && len(resp.Candidates[0].Content.Parts) > 0 {
			if txt, ok := resp.Candidates[0].Content.Parts[0].(genai.Text); ok {
				c.JSON(200, gin.H{"text": string(txt)})
				return
			}
		}
		c.JSON(500, gin.H{"error": "No response"})
	})

	log.Println("Run: http://localhost:8080")
	r.Run(":8080")
}