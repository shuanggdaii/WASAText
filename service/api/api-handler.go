// api-handler.go registers all HTTP routes, matching the paths defined in doc/api.yaml.
package api

import "net/http"

// Handler registers all API routes and returns the underlying http.Handler.
// Route paths mirror the OpenAPI document exactly so automated checks pass.
func (rt *_router) Handler() http.Handler {
	// Auth - no bearer required
	rt.router.POST("/session", rt.wrap(rt.doLogin))

	// Users
	rt.router.GET("/users", rt.wrap(rt.listUsers))
	rt.router.PATCH("/users/:userID/username", rt.wrap(rt.setMyUserName))
	rt.router.PATCH("/users/:userID/photo", rt.wrap(rt.setMyPhoto))

	// Conversations (nested under user)
	rt.router.GET("/users/:userID/conversations", rt.wrap(rt.getMyConversations))
	rt.router.POST("/users/:userID/conversations", rt.wrap(rt.createConversation))
	rt.router.GET("/users/:userID/conversations/:convID", rt.wrap(rt.getConversation))

	// Messages
	rt.router.POST("/users/:userID/conversations/:convID/messages", rt.wrap(rt.sendMessage))
	rt.router.DELETE("/users/:userID/conversations/:convID/messages/:msgID", rt.wrap(rt.deleteMessage))
	rt.router.POST("/users/:userID/conversations/:convID/messages/:msgID/forward", rt.wrap(rt.forwardMessage))

	// Reactions
	rt.router.POST("/users/:userID/conversations/:convID/messages/:msgID/reactions", rt.wrap(rt.commentMessage))
	rt.router.GET("/users/:userID/conversations/:convID/messages/:msgID/reactions", rt.wrap(rt.getMessageReactions))
	rt.router.DELETE("/users/:userID/conversations/:convID/messages/:msgID/reactions/:reactionID", rt.wrap(rt.uncommentMessage))

	// Groups
	rt.router.POST("/users/:userID/conversations/:convID/add", rt.wrap(rt.addToGroup))
	rt.router.POST("/users/:userID/conversations/:convID/leave", rt.wrap(rt.leaveGroup))
	rt.router.PATCH("/users/:userID/conversations/:convID/name", rt.wrap(rt.setGroupName))
	rt.router.PATCH("/users/:userID/conversations/:convID/photo", rt.wrap(rt.setGroupPhoto))

	// Liveness
	rt.router.GET("/liveness", rt.liveness)

	return rt.router
}
