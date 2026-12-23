import adminAccessKeys from './adminAccessKeys'
import mcp from './mcp'
import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import asyncImageTasks from './asyncImageTasks'
import imageWorkflow from './imageWorkflow'
import admin from './admin'
import misc from './misc'
import apiKeyAnalytics from './apiKeyAnalytics'

export default {
  apiKeyAnalytics,
  adminAccessKeys,
  mcp,
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  ...asyncImageTasks,
  ...imageWorkflow,
  admin,
  ...misc,
}
