package main

import (
	"fmt"
	"log"
	"net/http"
	"path"
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/contrib/static"
	"github.com/gin-gonic/gin"
)

// Version of the service
const version = "2.15.0"

/**
 * MAIN
 */
func main() {
	log.Printf("===> Virgo4 client service staring up <===")

	log.Printf("Loading service configuration")
	cfg := LoadConfig()

	log.Printf("Initialize service")
	svc, err := InitService(version, cfg)
	if err != nil {
		log.Fatal(err.Error())
	}

	log.Printf("Setup routes...")
	gin.SetMode(gin.ReleaseMode)
	gin.DisableConsoleColor()
	router := gin.Default()
	router.Use(cors.Default())

	router.GET("/version", svc.GetVersion)
	router.GET("/healthcheck", svc.HealthCheck)
	router.GET("/config", svc.GetConfig)
	router.POST("/authorize", svc.authorizeGuest)

	// No version headers for RSS
	apiWithoutVersion := router.Group("/api")
	apiWithoutVersion.GET("/searches/:token/rss", svc.GetRSSFeed)

	// all other api routes ensure virgo versions are correct
	api := router.Group("/api")
	api.Use(svc.versionMiddleware)

	api.POST("/error", svc.LogClientError)

	api.GET("/bookmarks/:token", svc.GetPublicBookmarks)
	api.GET("/codes", svc.AuthMiddleware, svc.GetCodes)

	// signed in user changes their passeord
	api.POST("/change_password", svc.AuthMiddleware, svc.ChangePassword)

	// signed out user forgot password sequance
	api.POST("/forgot_password", svc.requestPasswordReset)
	api.POST("/reset_password", svc.resetPassword)

	api.GET("/searches/:token", svc.AuthMiddleware, svc.GetSearch)
	api.GET("/availability/:id", svc.AuthMiddleware, svc.getItemAvailability)

	api.POST("/coursereserves", svc.AuthMiddleware, svc.createCourseReserves)
	api.POST("/coursereserves/validate", svc.AuthMiddleware, svc.validateCourseReserves)
	api.GET("/coursereserves/search", svc.AuthMiddleware, svc.searchCourseReserves)

	users := api.Group("/users").Use(svc.AuthMiddleware, svc.UserMiddleware)
	users.GET("/:uid", svc.GetUser)
	users.GET("/:uid/illiad", svc.GetILLiadRequests)
	users.GET("/:uid/bills", svc.GetUserBills)
	users.GET("/:uid/checkouts.csv", svc.DownloadUserCheckouts)
	users.GET("/:uid/checkouts", svc.GetUserCheckouts)
	users.GET("/:uid/holds", svc.GetUserHolds)
	users.POST("/:uid/checkouts/renew", svc.RenewCheckouts)
	users.GET("/:uid/preferences", svc.GetPreferences)
	users.POST("/:uid/preferences", svc.SavePreferences)
	users.POST("/:uid/contact", svc.RequestContactUpdate)

	users.GET("/:uid/searches", svc.GetUserSavedSearches)
	users.GET("/:uid/searches/exists", svc.SavedSearchExists)
	users.POST("/:uid/searches", svc.SaveSearch)
	users.DELETE("/:uid/searches/:id", svc.DeleteSavedSearch)
	users.DELETE("/:uid/searches", svc.DeleteAllSavedSearches)
	users.POST("/:uid/searches/:id/publish", svc.PublishSavedSearch)
	users.DELETE("/:uid/searches/:id/publish", svc.UnpublishSavedSearch)

	users.POST("/:uid/bookmarks/manage", svc.ManageBookmarkStorage)
	users.POST("/:uid/bookmarks/folders/add", svc.AddBookmarkFolder)
	users.DELETE("/:uid/bookmarks/folders/:id", svc.DeleteBookmarkFolder)
	users.POST("/:uid/bookmarks/folders/:id/delete", svc.DeleteBookmarks)
	users.POST("/:uid/bookmarks/folders/:id/sort", svc.ReorderBookmarks)
	users.POST("/:uid/bookmarks/folders/:id", svc.UpdateBookmarkFolder)
	users.POST("/:uid/bookmarks/folders/:id/refresh", svc.RefreshBookmarks)
	users.DELETE("/:uid/bookmarks/folders/:id/publish", svc.UnpublishBookmarkFolder)
	users.POST("/:uid/bookmarks/folders/:id/publish", svc.PublishBookmarkFolder)
	users.POST("/:uid/bookmarks/add", svc.AddBookmark)

	api.POST("/requests/hold", svc.AuthMiddleware, svc.CreateHold)
	api.DELETE("/requests/hold", svc.AuthMiddleware, svc.DeleteHold)
	api.POST("/requests/scan", svc.AuthMiddleware, svc.CreateScan)
	api.POST("/requests/microform", svc.AuthMiddleware, svc.MicroformRequest)
	api.POST("/requests/standalone/scan", svc.AuthMiddleware, svc.CreateStandaloneScan)
	api.POST("/requests/standalone/borrow", svc.AuthMiddleware, svc.CreateStandaloneBorrowRequest)
	api.POST("/requests/standalone/remediate", svc.AuthMiddleware, svc.pdfRemediationRequest)
	api.GET("/requests/standalone/outstanding", svc.AuthMiddleware, svc.getOutstandingStandaloneRequests)
	api.POST("/requests/openurl", svc.AuthMiddleware, svc.CreateOpenURLRequest)
	api.POST("/requests/account", svc.AuthMiddleware, svc.CreateAccountRequest)

	api.POST("/illiad/register", svc.AuthMiddleware, svc.illiadRegistrationRequest)

	api.POST("/pickuplibraries", svc.AuthMiddleware, svc.AddPickupLibrary)
	api.POST("/pickuplibraries/:id/update", svc.AuthMiddleware, svc.UpdatePickupLibrary)
	api.DELETE("/pickuplibraries/:id", svc.AuthMiddleware, svc.DeletePickupLibrary)

	api.POST("/feedback", svc.AuthMiddleware, svc.SendFeedback)

	api.POST("/createTempAccount", svc.AuthMiddleware, svc.CreateTempAccount)
	api.GET("/activateTempAccount/:token", svc.ActivateTempAccount)

	admin := api.Group("/admin")
	{
		admin.POST("/claims", svc.AuthMiddleware, svc.SetAdminClaims)
	}

	auth := router.Group("/authenticate")
	{
		auth.GET("/netbadge", svc.NetbadgeAuthentication)
		auth.POST("/public", svc.PublicAuthentication)
		// server-to-server only: trusted callers present the exchange key (see exchange.go)
		auth.POST("/exchange", svc.TokenExchange)
	}
	api.POST("/reauth/:uid", svc.refreshAuthentication)
	api.POST("/signout", svc.signOut)

	router.GET("/", func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		c.File("./public/index.html")
	})

	// Build output in /assets has a content hash in its name, so it never changes and can be cached forever.
	router.Use(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/assets/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		}
	})
	// Note: in dev mode, this is never actually used. The front end is served
	// by yarn and it proxies all requests to the API to the routes above
	router.Use(static.Serve("/", static.LocalFile("./public", true)))

	// add a catchall route that renders the index page.
	// based on no-history config setup info here:
	//    https://router.vuejs.org/guide/essentials/history-mode.html#example-server-configurations
	router.NoRoute(func(c *gin.Context) {
		// A missing build file (usually requested by a tab still running a previous release) must
		// be a real 404. Returning index.html here would hand HTML to the browser as JavaScript.
		if isStaticAssetRequest(c.Request.URL.Path) {
			c.Header("Cache-Control", "no-store")
			c.String(http.StatusNotFound, "not found")
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.File("./public/index.html")
	})

	portStr := fmt.Sprintf(":%d", cfg.Port)
	log.Printf("Start service v%s on port %s", version, portStr)
	// pprof.Register(router)
	log.Fatal(router.Run(portStr))
}

// isStaticAssetRequest reports whether the request is for a build file (js, css, etc) rather than
// a client-side route that should be answered with index.html
func isStaticAssetRequest(urlPath string) bool {
	if strings.HasPrefix(urlPath, "/assets/") {
		return true
	}
	// older builds wrote their files to the site root (/index12345.js). Only check extensions
	// there so client routes with IDs that contain dots are unaffected.
	if strings.Count(urlPath, "/") > 1 {
		return false
	}
	switch strings.ToLower(path.Ext(urlPath)) {
	case ".js", ".mjs", ".css", ".map", ".woff", ".woff2", ".ttf", ".eot", ".svg", ".png", ".jpg", ".jpeg", ".gif", ".ico", ".webp":
		return true
	}
	return false
}
