/*
 *  Copyright (c) 2026, WSO2 LLC. (http://www.wso2.org) All Rights Reserved.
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

package xds

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFilterApplicationAttributes(t *testing.T) {
	attributes := map[string]string{
		"app_display_name": "my-app",
		"scopes":           "scope1 scope2 scope3",
		"asgardeo_app_id":  "070b8f30-5eaf-4392-99cb-a4e9c1cc53e3",
		"isChoreoManaged":  "true",
	}

	filtered := filterApplicationAttributes(attributes, []string{"app_display_name"})
	assert.Equal(t, map[string]string{"app_display_name": "my-app"}, filtered,
		"Only the allowed application attributes should be sent to the enforcer")

	filtered = filterApplicationAttributes(attributes, []string{"app_display_name", "not_set_attribute"})
	assert.Equal(t, map[string]string{"app_display_name": "my-app"}, filtered,
		"Allowed attributes that are not set on the application should not be added")

	assert.Nil(t, filterApplicationAttributes(attributes, []string{}),
		"No attribute should be sent when the allow list is empty")
	assert.Nil(t, filterApplicationAttributes(nil, []string{"app_display_name"}),
		"Applications without attributes should not get an empty attribute map")
}
