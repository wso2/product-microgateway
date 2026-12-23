/*
 *  Copyright (c) 2026, WSO2 LLC. (http://www.wso2.com) All Rights Reserved.
 *
 *  Licensed under the Apache License, Version 2.0 (the "License");
 *  you may not use this file except in compliance with the License.
 *  You may obtain a copy of the License at
 *
 *  http://www.apache.org/licenses/LICENSE-2.0
 *
 *  Unless required by applicable law or agreed to in writing, software
 *  distributed under the License is distributed on an "AS IS" BASIS,
 *  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 *  See the License for the specific language governing permissions and
 *  limitations under the License.
 *
 */

package messaging

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/wso2/product-microgateway/adapter/internal/discovery/xds"
	"github.com/wso2/product-microgateway/adapter/pkg/eventhub/types"
)

func apiEventData(uuid string, timeStamp int64, eventType string) []byte {
	return apiEventDataForLabels(uuid, timeStamp, eventType, []string{"Default"})
}

func apiEventDataForLabels(uuid string, timeStamp int64, eventType string, labels []string) []byte {
	quotedLabels := make([]string, len(labels))
	for i, label := range labels {
		quotedLabels[i] = fmt.Sprintf("%q", label)
	}
	return []byte(fmt.Sprintf(`{"uuid":%q,"apiName":"PizzaShack","apiVersion":"v1","apiContext":"/pizzashack/v1",`+
		`"apiType":"HTTP","apiStatus":"CREATED","tenantDomain":"carbon.super","eventId":"e1",`+
		`"timeStamp":%d,"type":%q,"gatewayLabels":[%s]}`, uuid, timeStamp, eventType,
		strings.Join(quotedLabels, ",")))
}

// clearTimestampsAfterTest drops the timestamps a test recorded, so that it can
// run again in the same process.
func clearTimestampsAfterTest(t *testing.T, uuid string, labels ...string) {
	t.Cleanup(func() {
		for _, label := range labels {
			delete(apiListTimeStampMap, uuid+":"+label)
		}
	})
}

// handleAPIEvents keeps the timestamp of the last event it applied per API and
// gateway, so that an event arriving after a newer one for the same API is
// dropped instead of being applied over it. This checks that the timestamp it
// records is the one carried by the event.
func TestAPIEventTimestampIsRecordedForTheOrderingGuard(t *testing.T) {
	uuid := "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"
	clearTimestampsAfterTest(t, uuid, "Default")

	handleAPIEvents(apiEventData(uuid, 1700000000000, "API_CREATE"), "API_CREATE")
	assert.Equal(t, int64(1700000000000), apiListTimeStampMap[uuid+":Default"],
		"the timestamp of the event that was applied should be recorded for the API and gateway")

	handleAPIEvents(apiEventData(uuid, 1600000000000, "API_CREATE"), "API_CREATE")
	assert.Equal(t, int64(1700000000000), apiListTimeStampMap[uuid+":Default"],
		"an event older than the one already applied should not replace the recorded timestamp")
}

// The guard is kept per API and gateway label, so a stale event for one label
// must not stop the event from being applied to the other labels it names.
func TestStaleEventForOneLabelDoesNotSkipTheOthers(t *testing.T) {
	uuid := "9f8e7d6c-5b4a-4392-8170-6f5e4d3c2b1a"
	clearTimestampsAfterTest(t, uuid, "Default", "Prod")

	handleAPIEvents(apiEventDataForLabels(uuid, 1700000000000, "API_CREATE", []string{"Default"}), "API_CREATE")
	assert.Equal(t, int64(1700000000000), apiListTimeStampMap[uuid+":Default"])

	handleAPIEvents(apiEventDataForLabels(uuid, 1600000000000, "API_CREATE", []string{"Default", "Prod"}), "API_CREATE")
	assert.Equal(t, int64(1700000000000), apiListTimeStampMap[uuid+":Default"],
		"the stale label keeps the timestamp of the event already applied")
	assert.Equal(t, int64(1600000000000), apiListTimeStampMap[uuid+":Prod"],
		"the label without a newer event should still be processed")
}

// A removal applies only to the labels it is not stale for, so the API stays on
// the label that a newer event was already applied to.
func TestStaleRemovalKeepsTheAPIOnThatLabel(t *testing.T) {
	uuid := "5d4c3b2a-1f0e-4d9c-8b7a-6e5f4d3c2b1a"
	clearTimestampsAfterTest(t, uuid, "Default", "Prod")
	apiList := &types.APIList{List: []types.API{{UUID: uuid, Name: "PizzaShack", Version: "v1"}}}
	xds.MarshalAPIMetataAndReturnList(apiList, nil, "Default")
	xds.MarshalAPIMetataAndReturnList(apiList, nil, "Prod")

	handleAPIEvents(apiEventDataForLabels(uuid, 1700000000000, "API_CREATE", []string{"Default"}), "API_CREATE")
	handleAPIEvents(apiEventDataForLabels(uuid, 1600000000000, removeAPIFromGateway, []string{"Default", "Prod"}),
		removeAPIFromGateway)

	assert.True(t, xds.CheckIfAPIMetadataIsAlreadyAvailable(uuid, "Default"),
		"the label with a newer event should keep the API")
	assert.False(t, xds.CheckIfAPIMetadataIsAlreadyAvailable(uuid, "Prod"),
		"the label without a newer event should lose the API")
	assert.Equal(t, int64(1700000000000), apiListTimeStampMap[uuid+":Default"])
	assert.Equal(t, int64(1600000000000), apiListTimeStampMap[uuid+":Prod"])

	handleAPIEvents(apiEventDataForLabels(uuid, 1800000000000, removeAPIFromGateway, []string{"Default"}),
		removeAPIFromGateway)
	assert.False(t, xds.CheckIfAPIMetadataIsAlreadyAvailable(uuid, "Default"),
		"a removal newer than the last event should be applied")
}
