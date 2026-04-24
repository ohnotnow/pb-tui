package main

import "time"

type User struct {
	UserID int    `json:"userID"`
	Name   string `json:"name"`
}

type Category struct {
	CategoryID       int    `json:"categoryID"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	URL              string `json:"url"`
	CountDiscussions int    `json:"countDiscussions"`
	CountComments    int    `json:"countComments"`
}

type Discussion struct {
	DiscussionID    int       `json:"discussionID"`
	Name            string    `json:"name"`
	Body            string    `json:"body"`
	Format          string    `json:"format"`
	CategoryID      int       `json:"categoryID"`
	DateInserted    time.Time `json:"dateInserted"`
	DateLastComment time.Time `json:"dateLastComment"`
	InsertUser      User      `json:"insertUser"`
	CountComments   int       `json:"countComments"`
	CountViews      int       `json:"countViews"`
	Pinned          bool      `json:"pinned"`
	Closed          bool      `json:"closed"`
	URL             string    `json:"url"`
}

type Comment struct {
	CommentID    int       `json:"commentID"`
	DiscussionID int       `json:"discussionID"`
	Body         string    `json:"body"`
	Format       string    `json:"format"`
	DateInserted time.Time `json:"dateInserted"`
	InsertUser   User      `json:"insertUser"`
	Score        int       `json:"score"`
}
