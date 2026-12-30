package approutegen

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/RevoTale/no-js/v2/framework/metagen"
	frameworkrouter "github.com/RevoTale/no-js/v2/framework/router"
)

func writeNotFoundPageFunc(
	buffer *bytes.Buffer,
	root templateDef,
	layouts map[string]templateDef,
	notFounds map[string]templateDef,
	slotNames map[string][]string,
	contractsByID map[string]routeContractDef,
	notFoundAssets map[string]metagen.ClientAssets,
) error {
	notFoundKeys := make([]string, 0, len(notFounds))
	for routeID := range notFounds {
		notFoundKeys = append(notFoundKeys, routeID)
	}
	sort.Strings(notFoundKeys)

	buffer.WriteString(
		"func renderNotFoundPage(resolvers RouteResolvers, runtime framework.RuntimeContext[*view.Context], " +
			"r *http.Request, " +
			"notFound framework.NotFoundContext) (templ.Component, error) {\n",
	)
	buffer.WriteString("\tpathValue := strings.TrimSpace(notFound.RequestPath)\n")
	buffer.WriteString("\tif pathValue == \"\" {\n")
	buffer.WriteString("\t\tpathValue = \"/\"\n")
	buffer.WriteString("\t}\n")
	buffer.WriteString("\trouteID, paramsPath := nearestNotFoundRoute(notFound)\n")
	buffer.WriteString("\tr = withNotFoundRequestInfo(r, notFound)\n")
	buffer.WriteString("\tappCtx := runtime.AppContext()\n")
	buffer.WriteString("\tswitch routeID {\n")
	for _, routeID := range notFoundKeys {
		if routeID == "" {
			continue
		}
		notFound := notFounds[routeID]
		contract, ok := contractsByID[routeID]
		if !ok {
			return fmt.Errorf("missing route contract for not-found route %q", routeID)
		}
		writef(buffer, "\tcase %q:\n", routeID)
		writeNotFoundParams(buffer, "\t\t", contract)
		writef(
			buffer,
			"\t\tmeta, err := %s(resolvers, runtime, r, notFound, params)\n",
			notFoundMetadataFuncName(notFound),
		)
		buffer.WriteString("\t\tif err != nil {\n")
		buffer.WriteString("\t\t\treturn nil, err\n")
		buffer.WriteString("\t\t}\n")
		buffer.WriteString(
			"\t\tmeta = finalizeNotFoundMetadata(requestContext(r), meta, " +
				"notFoundClientAssets(routeID))\n",
		)
		writef(
			buffer,
			"\t\tview, err := resolvers.%s(requestContext(r), appCtx, r, notFound, params)\n",
			resolveNotFoundMethod(notFound),
		)
		buffer.WriteString("\t\tif err != nil {\n")
		buffer.WriteString("\t\t\treturn nil, err\n")
		buffer.WriteString("\t\t}\n")
		writef(buffer, "\t\tcomponent := %s.NotFound(view, pathValue)\n", notFound.ModuleName)
		chain := layoutChain(routeID, layouts)
		layoutModelVars, err := writeResolveLayoutModels(
			buffer,
			"\t\t",
			chain,
			contractsByID,
			"requestContext(r)",
			"params",
			contract.Params,
			"appCtx",
		)
		if err != nil {
			return err
		}
		for idx := len(chain) - 1; idx >= 0; idx-- {
			layout := chain[idx]
			expr := layoutInvocationExpr(
				layout,
				slotNames[layout.RouteID],
				"meta",
				layoutModelVars[layout.RouteID],
				"component",
				nil,
			)
			writef(buffer, "\t\tcomponent = %s\n", expr)
		}
		writef(buffer, "\t\treturn %s.RootLayout(meta, notFound.Locale, component), nil\n", root.ModuleName)
	}

	rootNotFound := notFounds[""]
	rootContract, ok := contractsByID[""]
	if !ok {
		return fmt.Errorf("missing route contract for root not-found route")
	}
	buffer.WriteString("\tdefault:\n")
	writeNotFoundParams(buffer, "\t\t", rootContract)
	writef(
		buffer,
		"\t\tmeta, err := %s(resolvers, runtime, r, notFound, params)\n",
		notFoundMetadataFuncName(rootNotFound),
	)
	buffer.WriteString("\t\tif err != nil {\n")
	buffer.WriteString("\t\t\treturn nil, err\n")
	buffer.WriteString("\t\t}\n")
	buffer.WriteString(
		"\t\tmeta = finalizeNotFoundMetadata(requestContext(r), meta, " +
			"notFoundClientAssets(routeID))\n",
	)
	writef(
		buffer,
		"\t\tview, err := resolvers.%s(requestContext(r), appCtx, r, notFound, params)\n",
		resolveNotFoundMethod(rootNotFound),
	)
	buffer.WriteString("\t\tif err != nil {\n")
	buffer.WriteString("\t\t\treturn nil, err\n")
	buffer.WriteString("\t\t}\n")
	writef(buffer, "\t\tcomponent := %s.NotFound(view, pathValue)\n", rootNotFound.ModuleName)
	rootChain := layoutChain("", layouts)
	layoutModelVars, err := writeResolveLayoutModels(
		buffer,
		"\t\t",
		rootChain,
		contractsByID,
		"requestContext(r)",
		"params",
		rootContract.Params,
		"appCtx",
	)
	if err != nil {
		return err
	}
	for idx := len(rootChain) - 1; idx >= 0; idx-- {
		layout := rootChain[idx]
		expr := layoutInvocationExpr(
			layout,
			slotNames[layout.RouteID],
			"meta",
			layoutModelVars[layout.RouteID],
			"component",
			nil,
		)
		writef(buffer, "\t\tcomponent = %s\n", expr)
	}
	writef(buffer, "\t\treturn %s.RootLayout(meta, notFound.Locale, component), nil\n", root.ModuleName)
	buffer.WriteString("\t}\n")
	buffer.WriteString("}\n\n")

	for _, routeID := range notFoundKeys {
		notFound := notFounds[routeID]
		contract, ok := contractsByID[routeID]
		if !ok {
			return fmt.Errorf("missing route contract for not-found route %q", routeID)
		}
		if err := writeNotFoundMetadataFunc(buffer, layouts, notFound, contract, contractsByID); err != nil {
			return err
		}
	}
	writeFinalizeNotFoundMetadataFunc(buffer)
	writeClientAssetsSwitchFunc(buffer, "notFoundClientAssets", notFoundAssets)

	writeNotFoundMatcher(buffer, notFounds)
	return nil
}

func writeNotFoundMatcher(buffer *bytes.Buffer, notFounds map[string]templateDef) {
	buffer.WriteString("func nearestNotFoundRoute(notFound framework.NotFoundContext) (string, string) {\n")
	if len(notFounds) == 1 {
		buffer.WriteString("\treturn \"\", \"/\"\n}\n\n")
		return
	}

	owners := make([]templateDef, 0, len(notFounds)-1)
	patternCounts := make(map[string]int)
	for id, owner := range notFounds {
		if id == "" {
			continue
		}
		owners = append(owners, owner)
		patternCounts[patternKeyForSegments(owner.PublicSegments)]++
	}
	sort.Slice(owners, func(i, j int) bool {
		left, right := owners[i], owners[j]
		if cmp := compareRouteSegmentSpecificity(left.PublicSegments, right.PublicSegments); cmp != 0 {
			return cmp > 0
		}
		return left.RouteID < right.RouteID
	})

	buffer.WriteString(`
	candidate := path.Clean("/" + notFoundStrippedPath(notFound))
	depth := strings.Count(strings.TrimSuffix(candidate, "/"), "/")
	owners := [...]struct {
		id, pattern string
		byPath bool
		depth int
	}{
`)
	for _, owner := range owners {
		// Group-only and ambiguous patterns need an actual matched route to identify the owner.
		byPath := owner.PublicRouteID != "" && patternCounts[patternKeyForSegments(owner.PublicSegments)] == 1
		// Match each pattern once, at its own depth. Catch-alls consume the entire remaining path.
		matchDepth := strconv.Itoa(len(owner.PublicSegments))
		for _, segment := range owner.PublicSegments {
			if segment.Kind == frameworkrouter.SegmentCatchAll || segment.Kind == frameworkrouter.SegmentOptionalCatchAll {
				matchDepth = "depth"
				break
			}
		}
		writef(buffer, "\t\t{id: %q, pattern: %q, byPath: %t, depth: %s},\n",
			owner.RouteID, routePattern(owner.PublicRouteID), byPath, matchDepth)
	}
	buffer.WriteString(`
	}

	// The internal ID includes route groups. Only ancestors of the matched route can own its 404.
	matchedID := strings.Trim(notFound.MatchedRouteID, "/")
	ownerID := ""
	if matchedID != "" {
		for _, owner := range owners {
			if len(owner.id) > len(ownerID) && (matchedID == owner.id || strings.HasPrefix(matchedID, owner.id + "/")) {
				ownerID = owner.id
			}
		}
		if ownerID == "" {
			return "", "/"
		}
	}

	// Parse the owner's path only. The full request path stays available to resolvers and templates.
	pattern := notFound.MatchedRoutePattern
	for {
		for _, owner := range owners {
			if owner.depth != depth || (ownerID != "" && owner.id != ownerID) {
				continue
			}
			if ownerID == "" && pattern != "" && pattern != owner.pattern && !strings.HasPrefix(pattern, owner.pattern + "/") {
				continue
			}
			if _, ok := router.MatchPathPattern(owner.pattern, candidate); !ok {
				continue
			}
			if ownerID == "" && !owner.byPath {
				// Ambiguous public path. Try its parent before considering a different branch.
				break
			}
			return owner.id, candidate
		}
		end := strings.LastIndexByte(candidate, '/')
		if end <= 0 {
			return ownerID, "/"
		}
		candidate = candidate[:end]
		depth--
	}
}

`)
}

type paramAssignment struct {
	TargetField string
	SourceField string
}

func mapPageParamsByName(params []routeParamDef) map[string]routeParamDef {
	byName := make(map[string]routeParamDef, len(params))
	for _, param := range params {
		byName[param.Name] = param
	}
	return byName
}

func layoutParamAssignments(
	pageParamsByName map[string]routeParamDef,
	layoutParams []routeParamDef,
) ([]paramAssignment, error) {
	assignments := make([]paramAssignment, 0, len(layoutParams))
	for _, layoutParam := range layoutParams {
		pageParam, ok := pageParamsByName[layoutParam.Name]
		if !ok {
			return nil, fmt.Errorf("missing param %q on page route", layoutParam.Name)
		}
		assignments = append(assignments, paramAssignment{
			TargetField: layoutParam.FieldName,
			SourceField: pageParam.FieldName,
		})
	}
	return assignments, nil
}

func writeParamsAssignment(
	buffer *bytes.Buffer,
	indent string,
	targetVar string,
	targetTypeName string,
	sourceVar string,
	sourceParams []routeParamDef,
	targetParams []routeParamDef,
) error {
	writef(buffer, "%s%s := route_resolvers.%s{}\n", indent, targetVar, targetTypeName)
	if len(targetParams) == 0 {
		return nil
	}
	assignments, err := layoutParamAssignments(mapPageParamsByName(sourceParams), targetParams)
	if err != nil {
		return err
	}
	for _, assignment := range assignments {
		writef(buffer, "%s%s.%s = %s.%s\n", indent, targetVar, assignment.TargetField, sourceVar, assignment.SourceField)
	}
	return nil
}

func writeNotFoundParams(buffer *bytes.Buffer, indent string, contract routeContractDef) {
	writef(buffer, "%sparams, _ := %s(paramsPath)\n", indent, parseParamsFuncNameForContract(contract))
}

func notFoundMetadataFuncName(notFound templateDef) string {
	return "resolve" + routeNameFromSegments(notFound.Segments) + "NotFoundMetadata"
}

func writeNotFoundMetadataFunc(
	buffer *bytes.Buffer,
	layouts map[string]templateDef,
	notFound templateDef,
	contract routeContractDef,
	contractsByID map[string]routeContractDef,
) error {
	writef(
		buffer,
		"func %s(resolvers RouteResolvers, runtime framework.RuntimeContext[*view.Context], "+
			"r *http.Request, notFound framework.NotFoundContext, params route_resolvers.%s) "+
			"(metagen.Metadata, error) {\n",
		notFoundMetadataFuncName(notFound),
		contract.ParamsTypeName,
	)
	buffer.WriteString(
		"\tmetaCtx := framework.NewMetaContext(requestContext(r), runtime.AppContext(), " +
			"r, runtime.ResolveRoot(r), runtime.I18n())\n",
	)
	buffer.WriteString("\trootMeta, err := resolvers.MetaGenRootLayout(metaCtx)\n")
	buffer.WriteString("\tif err != nil {\n")
	buffer.WriteString("\t\treturn metagen.Metadata{}, err\n")
	buffer.WriteString("\t}\n")
	buffer.WriteString("\tmetaLayers := []metagen.Metadata{rootMeta}\n")

	for _, layout := range layoutChain(notFound.RouteID, layouts) {
		if layout.RouteID == "" {
			continue
		}
		layoutContract, ok := contractsByID[layout.RouteID]
		if !ok {
			return fmt.Errorf("missing route contract for layout route %q", layout.RouteID)
		}
		paramsVar := layoutParamsVarName(layout)
		if err := writeParamsAssignment(
			buffer,
			"\t",
			paramsVar,
			layoutContract.ParamsTypeName,
			"params",
			contract.Params,
			layoutContract.Params,
		); err != nil {
			return fmt.Errorf("not-found route %q layout %q metadata params: %w", notFound.RouteID, layout.RouteID, err)
		}
		metaVar := layoutMetaVarName(layout)
		writef(buffer, "\t%s, err := resolvers.%s(metaCtx, %s)\n", metaVar, metaGenLayoutMethod(layout), paramsVar)
		buffer.WriteString("\tif err != nil {\n")
		buffer.WriteString("\t\treturn metagen.Metadata{}, err\n")
		buffer.WriteString("\t}\n")
		writef(buffer, "\tmetaLayers = append(metaLayers, %s)\n", metaVar)
	}

	writef(
		buffer,
		"\tnotFoundMeta, err := resolvers.%s(metaCtx, notFound, params)\n",
		metaGenNotFoundMethod(notFound),
	)
	buffer.WriteString("\tif err != nil {\n")
	buffer.WriteString("\t\treturn metagen.Metadata{}, err\n")
	buffer.WriteString("\t}\n")
	buffer.WriteString("\tmetaLayers = append(metaLayers, notFoundMeta)\n")
	buffer.WriteString("\treturn metagen.MergeAll(metaLayers...), nil\n")
	buffer.WriteString("}\n\n")
	return nil
}

func layoutMetaVarName(layout templateDef) string {
	return strings.ToLower(routeNameFromSegments(layout.Segments)) + "LayoutMeta"
}

func writeFinalizeNotFoundMetadataFunc(buffer *bytes.Buffer) {
	buffer.WriteString(
		"func finalizeNotFoundMetadata(ctx context.Context, meta metagen.Metadata, " +
			"assets metagen.ClientAssets) metagen.Metadata {\n",
	)
	buffer.WriteString("\tmeta = metagen.Merge(meta, metagen.Metadata{\n")
	buffer.WriteString("\t\tRobots: &metagen.Robots{\n")
	buffer.WriteString("\t\t\tIndex: metagen.Bool(false),\n")
	buffer.WriteString("\t\t\tFollow: metagen.Bool(false),\n")
	buffer.WriteString("\t\t},\n")
	buffer.WriteString("\t})\n")
	buffer.WriteString("\tmeta = metagen.MergeManagedStylesheets(ctx, meta)\n")
	buffer.WriteString("\treturn metagen.MergeManagedClientAssets(ctx, meta, assets)\n")
	buffer.WriteString("}\n\n")
}

func layoutModelVarName(layout templateDef) string {
	return strings.ToLower(routeNameFromSegments(layout.Segments)) + "LayoutView"
}

func layoutParamsVarName(layout templateDef) string {
	return strings.ToLower(routeNameFromSegments(layout.Segments)) + "LayoutParams"
}

func defaultModelVarName(fallback templateDef) string {
	return strings.ToLower(routeNameFromSegments(fallback.Segments)) + "DefaultView"
}

func defaultParamsVarName(fallback templateDef) string {
	return strings.ToLower(routeNameFromSegments(fallback.Segments)) + "DefaultParams"
}

func writeResolveLayoutModels(
	buffer *bytes.Buffer,
	indent string,
	chain []templateDef,
	contractsByID map[string]routeContractDef,
	ctxExpr string,
	sourceParamsVar string,
	sourceParams []routeParamDef,
	appCtxExpr string,
) (map[string]string, error) {
	modelVars := make(map[string]string, len(chain))
	for _, layout := range chain {
		contract, ok := contractsByID[layout.RouteID]
		if !ok {
			return nil, fmt.Errorf("missing route contract for layout route %q", layout.RouteID)
		}
		paramsVar := layoutParamsVarName(layout)
		if err := writeParamsAssignment(
			buffer,
			indent,
			paramsVar,
			contract.ParamsTypeName,
			sourceParamsVar,
			sourceParams,
			contract.Params,
		); err != nil {
			return nil, fmt.Errorf("layout %q params: %w", layout.RouteID, err)
		}
		modelVar := layoutModelVarName(layout)
		writef(
			buffer,
			"%s%s, err := resolvers.%s(%s, %s, r, %s)\n",
			indent,
			modelVar,
			resolveLayoutMethod(layout),
			ctxExpr,
			appCtxExpr,
			paramsVar,
		)
		writef(buffer, "%sif err != nil {\n", indent)
		writef(buffer, "%s\treturn nil, err\n", indent)
		writef(buffer, "%s}\n", indent)
		modelVars[layout.RouteID] = modelVar
	}
	return modelVars, nil
}

func writeClientAssetsSwitchFunc(
	buffer *bytes.Buffer,
	funcName string,
	assetsByRoute map[string]metagen.ClientAssets,
) {
	buffer.WriteString("func " + funcName + "(routeID string) metagen.ClientAssets {\n")
	keys := make([]string, 0, len(assetsByRoute))
	for routeID, assets := range assetsByRoute {
		if clientAssetsEmpty(assets) {
			continue
		}
		keys = append(keys, routeID)
	}
	sort.Strings(keys)
	if len(keys) > 0 {
		buffer.WriteString("\tswitch routeID {\n")
		for _, routeID := range keys {
			writef(buffer, "\tcase %q:\n", routeID)
			writeClientAssetsReturn(buffer, "\t\t", assetsByRoute[routeID])
		}
		buffer.WriteString("\t}\n")
	}
	buffer.WriteString("\treturn metagen.ClientAssets{}\n")
	buffer.WriteString("}\n\n")
}

func writeClientAssetsLiteral(buffer *bytes.Buffer, indent string, assets metagen.ClientAssets) {
	if clientAssetsEmpty(assets) {
		return
	}
	buffer.WriteString(indent + "ClientAssets: metagen.ClientAssets{\n")
	writeClientAssetsFields(buffer, indent+"\t", assets)
	buffer.WriteString(indent + "},\n")
}

func writeClientAssetsReturn(buffer *bytes.Buffer, indent string, assets metagen.ClientAssets) {
	buffer.WriteString(indent + "return metagen.ClientAssets{\n")
	writeClientAssetsFields(buffer, indent+"\t", assets)
	buffer.WriteString(indent + "}\n")
}

func writeClientAssetsFields(buffer *bytes.Buffer, indent string, assets metagen.ClientAssets) {
	if len(assets.Stylesheets) > 0 {
		buffer.WriteString(indent + "Stylesheets: []string{\n")
		for _, stylesheet := range assets.Stylesheets {
			writef(buffer, indent+"\t%q,\n", stylesheet)
		}
		buffer.WriteString(indent + "},\n")
	}
	if len(assets.ModuleScripts) > 0 {
		buffer.WriteString(indent + "ModuleScripts: []string{\n")
		for _, script := range assets.ModuleScripts {
			writef(buffer, indent+"\t%q,\n", script)
		}
		buffer.WriteString(indent + "},\n")
	}
}

func clientAssetsEmpty(assets metagen.ClientAssets) bool {
	return len(assets.Stylesheets) == 0 && len(assets.ModuleScripts) == 0
}
