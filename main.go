package main

import (
	"log"
	"os"

	"arturgudiev/dashboard/app"
	"arturgudiev/dashboard/auth"
	"arturgudiev/dashboard/docs"
	"arturgudiev/dashboard/handlers"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

// @title           Dashboard API
// @version         1.0
// @description     Task management dashboard API server.
// @description     **Authentication:** Use `POST /users/login`, copy `accessToken` from the response, then click **Authorize** and paste it as the `access_token` cookie value. Alternatively, login from Swagger on the same host and cookies are sent automatically.

// @contact.name   API Support
// @contact.url    http://www.swagger.io/support
// @contact.email  support@swagger.io

// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html

// @host      localhost:8080
// @BasePath  /

// @schemes   http https

// @securityDefinitions.apikey AccessTokenCookie
// @in cookie
// @name access_token

// @security AccessTokenCookie

func main() {
	// Load .env file (ignore error if file doesn't exist)
	_ = godotenv.Load()

	// Check command-line arguments
	if len(os.Args) > 1 {
		command := os.Args[1]
		switch command {
		case "cli", "interactive":
			runCLI()
			return
		case "export":
			exportType := "definitions"
			jsonPath := ""
			if len(os.Args) > 2 {
				exportType = os.Args[2]
			}
			if len(os.Args) > 3 {
				jsonPath = os.Args[3]
			}
			var err error
			switch exportType {
			case "definitions":
				err = exportDefinitions(jsonPath)
			case "definition-aliases":
				err = exportDefinitionAliases(jsonPath)
			case "knowledge-bits", "knowledgebits":
				err = exportKnowledgeBits(jsonPath)
			default:
				log.Fatalf("Unknown export type: %s. Use 'definitions', 'definition-aliases', or 'knowledge-bits'", exportType)
			}
			if err != nil {
				log.Fatalf("Export failed: %v", err)
			}
			return
		case "sync-sequences":
			tables := os.Args[2:]
			if err := syncSequencesCLI(tables...); err != nil {
				log.Fatalf("Sync sequences failed: %v", err)
			}
			return
		case "import":
			// Import tasks/epics/stories/knowledge-nodes/aliases from JSON file
			importType := "tasks"
			jsonPath := ""
			if len(os.Args) > 2 {
				importType = os.Args[2]
			}
			if len(os.Args) > 3 {
				jsonPath = os.Args[3]
			}
			var err error
			switch importType {
			case "tasks":
				err = importTasks(jsonPath)
			case "epics":
				err = importEpics(jsonPath)
			case "stories":
				err = importStories(jsonPath)
			case "knowledge-nodes", "knowledgenodes":
				err = importKnowledgeNodes(jsonPath)
			case "definitions":
				err = importDefinitions(jsonPath)
			case "knowledge-bits", "knowledgebits":
				err = importKnowledgeBits(jsonPath)
			case "aliases":
				err = importAliases(jsonPath)
			case "aliases-files":
				err = importFileAliases(jsonPath)
			default:
				log.Fatalf("Unknown import type: %s. Use 'tasks', 'epics', 'stories', 'knowledge-nodes', 'definitions', 'knowledge-bits', or 'aliases'", importType)
			}
			if err != nil {
				log.Fatalf("Import failed: %v", err)
			}
			return
		case "parse-file-aliases":
			// Parse file aliases from aliases.json and create aliases_parsed_files.json
			inputPath := ""
			outputPath := ""
			if len(os.Args) > 2 {
				inputPath = os.Args[2]
			}
			if len(os.Args) > 3 {
				outputPath = os.Args[3]
			}
			if err := parseFileAliases(inputPath, outputPath); err != nil {
				log.Fatalf("Parse failed: %v", err)
			}
			return
		}
	}

	application, err := app.NewApp()
	if err != nil {
		log.Fatalf("Failed to initialize app: %v", err)
	}
	defer application.Close()

	// Swagger UI uses docs.SwaggerInfo.Host for "Try it out" requests.
	// Default empty host = same origin as the Swagger page (works with any published port).
	// Override with SWAGGER_HOST, e.g. "158.160.36.7:8083".
	if host := os.Getenv("SWAGGER_HOST"); host != "" {
		docs.SwaggerInfo.Host = host
	} else {
		docs.SwaggerInfo.Host = ""
	}

	// Setup Gin router
	router := gin.Default()

	// Configure CORS middleware - matching NodeJS server behavior
	config := cors.DefaultConfig()

	// Use a function to allow any origin (like NodeJS server does)
	// This is required when credentials: true (Firefox requirement)
	config.AllowOriginFunc = func(origin string) bool {
		// Allow requests with no origin (like mobile apps, curl, Postman)
		if origin == "" {
			log.Println("CORS: No origin header, allowing request")
			return true
		}
		// Log the origin for debugging
		log.Printf("CORS: Allowing origin: %s", origin)
		// Allow all origins (return true for any origin)
		return true
	}

	// Allow credentials (cookies, authorization headers)
	config.AllowCredentials = true
	// Allow all methods
	config.AllowMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"}
	// Allow common headers
	config.AllowHeaders = []string{
		"Origin",
		"Content-Type",
		"Content-Length",
		"Accept-Encoding",
		"X-CSRF-Token",
		"Authorization",
		"Accept",
		"X-Requested-With",
		"X-HTTP-Method-Override",
		"Access-Control-Request-Method",
		"Access-Control-Request-Headers",
	}
	// Cache preflight requests for 24 hours
	config.MaxAge = 86400

	// Apply CORS middleware
	router.Use(cors.New(config))

	// Require access token cookie on protected routes
	router.Use(auth.AuthMiddleware())

	// Explicitly handle OPTIONS requests for better compatibility (like NodeJS server)
	router.OPTIONS("/*path", func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		log.Printf("OPTIONS preflight request: %s %s Origin: %s", c.Request.Method, c.Request.URL.Path, origin)
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH, HEAD")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, Accept, Origin, X-HTTP-Method-Override")
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Max-Age", "86400")
		c.Status(204)
	})

	// Swagger UI route
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, func(c *ginSwagger.Config) {
		c.PersistAuthorization = true
	}))

	// Create handler instance
	h := handlers.NewHandler(application)

	router.GET("/", h.Root)
	router.GET("/tests", h.GetTests)
	router.POST("/parents-path", h.GetParentsPath)
	router.GET("/ws", h.ServeWS)

	// Task routes
	router.GET("/task/:id", h.GetTaskByID)
	router.PATCH("/task/:id", h.PatchTaskByID)
	router.GET("/task-report/:id", h.GetTaskReport)
	router.POST("/get-tasks", h.GetTasksByIDs)
	router.GET("/tasks/by-due-date", h.GetOpenTasksByDueDate)
	router.PUT("/add-anonymous-task/:count", h.AddAnonymousTask)
	router.GET("/done-tasks", h.GetDoneTasks)
	router.PUT("/finish-task/:id", h.FinishTask)
	router.PUT("/finish-tasks/", h.FinishTasks)
	router.PUT("/finish-tasks-by-ids/", h.FinishTasksByIDs)
	router.POST("/new-task", h.NewTask)
	router.POST("/new-hierarchical-tasks", h.NewHierarchicalTasks)
	router.PUT("/update-task", h.UpdateTask)
	router.POST("/change-tasks-order", h.ChangeTasksOrder)

	router.GET("/sequence-items", h.GetSequenceItems)
	router.GET("/sequence-owners", h.GetSequenceOwners)
	router.POST("/sequence-items", h.AppendSequenceItems)
	router.DELETE("/sequence-items", h.DeleteSequenceItem)

	router.GET("/inbox", h.ListInbox)
	router.POST("/inbox", h.CreateInboxItem)
	router.POST("/inbox/move", h.MoveInboxItems)
	router.DELETE("/inbox/:id", h.DeleteInboxItem)
	router.GET("/container-search", h.SearchContainers)

	// Repetitive task routes
	router.GET("/repetitive-tasks", h.GetRepetitiveTasks)
	router.GET("/repetitive-tasks/:id", h.GetRepetitiveTaskById)
	router.PATCH("/repetitive-tasks/:id", h.PatchRepetitiveTaskByID)
	router.POST("/repetitive-tasks/:id/executions", h.AddRepetitiveTaskExecution)
	router.GET("/repetitive-tasks/:id/executions", h.GetRepetitiveTaskExecutions)
	router.POST("/new-repetitive-task", h.NewRepetitiveTask)

	// Long task routes
	router.GET("/long-tasks", h.GetLongTasks)
	router.GET("/long-tasks/:id", h.GetLongTaskById)
	router.PATCH("/long-tasks/:id", h.PatchLongTaskByID)
	router.PUT("/long-tasks/:id/close", h.CloseLongTask)
	router.POST("/long-tasks/:id/submissions", h.AddLongTaskSubmission)
	router.GET("/long-tasks/:id/submissions", h.GetLongTaskSubmissions)
	router.POST("/long-tasks", h.NewLongTask)

	// Long task progresses
	router.GET("/long-tasks/:id/progresses", h.GetLongTaskProgresses)
	router.POST("/long-tasks/:id/progresses", h.AddLongTaskProgress)
	router.GET("/long-task-progresses/:id", h.GetLongTaskProgressByID)
	router.POST("/long-task-progresses/:id/submissions", h.AddLongTaskProgressSubmission)
	// router.GET("/long-task-progresses/:id/submissions", h.GetLongTaskProgressSubmissions)

	// Direction routes
	router.GET("/directions", h.GetDirections)
	router.GET("/directions/:id", h.GetDirectionById)
	router.PATCH("/directions/:id", h.PatchDirectionByID)
	router.POST("/directions/:id/submissions", h.AddDirectionSubmission)
	router.GET("/directions/:id/submissions", h.GetDirectionSubmissions)
	router.GET("/directions/:id/stats", h.GetDirectionStats)
	router.POST("/directions", h.NewDirection)

	// Problem routes
	router.GET("/problem/:id", h.GetProblemByID)
	router.PATCH("/problem/:id", h.PatchProblemByID)
	router.POST("/get-problems", h.GetProblemsByIDs)
	router.POST("/solve-problem/:id", h.SolveProblem)
	router.POST("/new-problem", h.NewProblem)
	router.PUT("/update-problem", h.UpdateProblem)

	// Knowledge node routes
	router.GET("/knowledge-node/:id", h.GetKnowledgeNodeByID)
	router.PATCH("/knowledge-node/:id", h.PatchKnowledgeNodeByID)
	router.POST("/get-knowledge-nodes", h.GetKnowledgeNodesByIDs)
	router.POST("/new-knowledge-node", h.NewKnowledgeNode)
	router.PUT("/update-knowledge-node", h.UpdateKnowledgeNode)

	router.GET("/definition/:id", h.GetDefinitionByID)
	router.PATCH("/definition/:id", h.PatchDefinitionByID)
	router.POST("/get-definitions", h.GetDefinitionsByIDs)
	router.POST("/new-definition", h.NewDefinition)
	router.PUT("/update-definition", h.UpdateDefinition)

	router.GET("/knowledge-bit/:id", h.GetKnowledgeBitByID)
	router.PATCH("/knowledge-bit/:id", h.PatchKnowledgeBitByID)
	router.POST("/get-knowledge-bits", h.GetKnowledgeBitsByIDs)
	router.POST("/new-knowledge-bit", h.NewKnowledgeBit)
	router.PUT("/update-knowledge-bit", h.UpdateKnowledgeBit)

	// Question routes
	router.GET("/question/:id", h.GetQuestionByID)
	router.PATCH("/question/:id", h.PatchQuestionByID)
	router.POST("/get-questions", h.GetQuestionsByIDs)
	router.POST("/new-question", h.NewQuestion)
	router.PUT("/update-question", h.UpdateQuestion)
	router.POST("/answer-question/:id", h.AnswerQuestion)

	// Stories routes
	router.GET("/story/:id", h.GetStoryByID)
	router.PATCH("/story/:id", h.PatchStoryByID)
	router.POST("/new-story", h.NewStory)
	router.POST("/get-stories", h.GetStoriesByIDs)
	router.PUT("/update-story", h.UpdateStory)

	// Epic routes
	router.GET("/epic/:id", h.GetEpicByID)
	router.PATCH("/epic/:id", h.PatchEpicByID)
	router.POST("/get-epics", h.GetEpicsByIDs)
	router.POST("/new-epic", h.NewEpic)
	router.PUT("/update-epic", h.UpdateEpic)
	router.GET("/epics", h.GetAllOpenEpics)

	// Log messages routes
	router.GET("/log-messages/:id", h.GetLogMessageByID)
	router.GET("/log-messages", h.GetLogMessages)
	router.POST("/log-messages", h.NewLogMessage)

	// Container variables routes
	router.POST("/container-variables", h.AddContainerVariable)
	router.PATCH("/container-variables/:id", h.PatchContainerVariable)
	router.DELETE("/container-variables/:id", h.RemoveContainerVariable)

	// Container checks routes
	router.POST("/container-checks", h.AddContainerCheck)
	router.PATCH("/container-checks/:id", h.PatchContainerCheck)
	router.DELETE("/container-checks/:id", h.RemoveContainerCheck)

	// Scripts routes (static /validate before /:id)
	router.GET("/scripts", h.ListScripts)
	router.POST("/scripts", h.CreateScript)
	router.POST("/scripts/validate", h.ValidateScript)
	router.GET("/scripts/:id", h.GetScript)
	router.PATCH("/scripts/:id", h.PatchScript)
	router.DELETE("/scripts/:id", h.DeleteScript)
	router.POST("/scripts/:id/run", h.RunScript)

	router.GET("/stats/tasks", h.GetTaskStats)
	router.GET("/stats/sets", h.GetSetStats)
	router.GET("/distractions", h.ListDistractions)
	router.POST("/distractions", h.CreateDistraction)

	// Task sets. Static /current paths before /task-sets/:id/report.
	router.POST("/task-sets", h.StartTaskSet)
	router.GET("/task-sets/current", h.GetCurrentTaskSet)
	router.POST("/task-sets/current/close", h.CloseTaskSet)
	router.POST("/task-sets/current/state", h.SetTaskSetState)
	router.POST("/task-sets/current/distractions", h.AddTaskSetDistractions)
	router.GET("/task-sets", h.ListTaskSets)
	router.GET("/task-sets/:id/report", h.GetTaskSetReport)

	// Work-state timer. Static /current paths before any /state-records/:id route.
	router.GET("/state-records/current", h.GetCurrentStateRecord)
	router.POST("/state-records/current/pause", h.PauseStateRecord)
	router.POST("/state-records/current/resume", h.ResumeStateRecord)
	router.POST("/state-records/current/stop", h.StopStateRecord)
	router.POST("/state-records", h.StartStateRecord)

	// Work lines. Static /current paths before any /work-lines/:id route.
	router.POST("/work-lines", h.StartWorkLine)
	router.GET("/work-lines/current", h.GetCurrentWorkLine)
	router.POST("/work-lines/current/close", h.CloseWorkLine)
	router.POST("/work-lines/current/state", h.SetWorkLineState)
	router.POST("/work-lines/current/storage", h.AddWorkLineStorage)
	router.POST("/work-lines/current/place", h.PlaceWorkLineItem)
	router.POST("/work-lines/current/start", h.StartWorkLineItem)
	router.POST("/work-lines/current/tasks", h.CreateWorkLineTask)
	router.POST("/work-lines/current/queue", h.AddWorkLineQueueTask)
	router.POST("/work-lines/current/queue/finish", h.FinishWorkLineQueueTask)
	router.POST("/work-lines/current/queue/work", h.WorkWorkLineQueueTask)
	router.POST("/work-lines/current/finish", h.FinishWorkLineItem)
	router.POST("/work-lines/current/distractions", h.AddWorkLineDistraction)

	// State routes
	router.GET("/states/:id", h.GetStateByID)
	router.GET("/states", h.GetAllStates)
	router.POST("/states", h.AddState)
	router.POST("/states/:id/requirements", h.AddStateRequirement)
	router.GET("/states/:id/requirements", h.GetStateRequirementsByStateID)

	// State requirements
	router.GET("/state-requirements", h.GetStateRequirementsByIDs)
	router.GET("/state-requirements/:id/checks", h.GetStateRequirementsChecksByStateRequirementID)
	router.POST("/state-requirements/:id/checks", h.AddStateRequirementCheck)
	// router.GET("/state-requirements/:id", h.GetStateRequirementByID)
	// router.POST("/state-requirements", h.AddStateRequirement)
	// router.PUT("/state-requirements/:id", h.UpdateStateRequirement)
	// router.DELETE("/state-requirements/:id", h.DeleteStateRequirement)

	// router.PUT("/states/:id", h.UpdateState)
	// router.DELETE("/states/:id", h.DeleteState)

	// Alias routes (static /container and /file paths before /:alias)
	router.GET("/aliases/container/:type/:id", h.GetAliasesByContainer)
	router.PUT("/aliases/container", h.UpdateContainerAliases)
	router.GET("/aliases/file/*filepath", h.GetAliasesByFile)
	router.PUT("/aliases/file", h.UpdateFileAliases)
	router.GET("/aliases/:alias", h.GetAliasByString)

	// Files routes (relative path under FILES_DIR; FILES_ENCRYPTED controls client crypto mode)
	// Content is under /files/content/* so it does not conflict with /files/config in Gin's router tree.
	router.GET("/files/config", h.GetFilesConfig)
	router.GET("/files", h.ListFiles)
	router.GET("/files/container/:type/:id", h.ListContainerFiles)
	router.GET("/files/parents-path/*filepath", h.GetFileParentsPath)
	router.GET("/files/content/*filepath", h.GetFile)
	router.PUT("/files/content/*filepath", h.PutFile)
	router.DELETE("/files/content/*filepath", h.DeleteFile)

	// User routes
	router.GET("/users/me", h.GetMe)
	router.GET("/users/:id", h.GetUser)
	router.POST("/users", h.AddUser)

	router.POST("/users/login", h.LoginUser)
	router.POST("/users/refresh", h.RefreshUserToken)
	router.POST("/users/logout", h.LogoutUser)

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Bind to all interfaces (0.0.0.0) to allow access from other machines
	address := "0.0.0.0:" + port
	log.Printf("Server starting on %s (accessible from network)", address)
	log.Fatal(router.Run(address))
}
