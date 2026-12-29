package service

import (
	"time"

	"dms-server-api/integrations/device"
)

// providerClient 便于同步函数签名阅读的类型别名。
type providerClient = device.Provider

func orderQuery(begin, end time.Time, page int) device.OrderQuery {
	return device.OrderQuery{BeginTime: begin, EndTime: end, PageIndex: page, PageSize: syncPageSize}
}

func incomeQuery(begin, end time.Time, page int) device.IncomeQuery {
	return device.IncomeQuery{BeginTime: begin, EndTime: end, PageIndex: page, PageSize: syncPageSize}
}

func faultQuery(begin, end time.Time, machineNum string) device.FaultQuery {
	return device.FaultQuery{MachineNum: machineNum, BeginTime: begin, EndTime: end}
}
