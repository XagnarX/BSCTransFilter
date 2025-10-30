import React, { useState, useEffect } from 'react';
import { Table, Tag, Button, message, Typography, Tooltip, Checkbox, Input, Space, Card } from 'antd';
import { CopyOutlined, ArrowRightOutlined, SearchOutlined } from '@ant-design/icons';
import axios from 'axios';
import moment from 'moment';
import type { ColumnsType } from 'antd/es/table';
import './TransactionList.css';

const { Text, Link } = Typography;

interface Transaction {
  id: number;
  block_number: number;
  timestamp: number;
  transaction_hash: string;
  from_address: string;
  to_address: string;
  value: string;
  transaction_type: string;
  gas: number;
  gas_used: number;
}

interface ListResponse {
  data: Transaction[];
  total: number;
  page: number;
  page_size: number;
  total_pages: number;
}

const TransactionList: React.FC = () => {
  const [data, setData] = useState<Transaction[]>([]);
  const [loading, setLoading] = useState(false);
  const [total, setTotal] = useState(0);
  const [currentPage, setCurrentPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([]);

  // Filter states
  const [startBlock, setStartBlock] = useState<string>('');
  const [endBlock, setEndBlock] = useState<string>('');
  const [minTxCount, setMinTxCount] = useState<string>('');

  useEffect(() => {
    fetchTransactions(currentPage, pageSize);
  }, [currentPage, pageSize, startBlock, endBlock, minTxCount]);

  const fetchTransactions = async (page: number, limit: number) => {
    setLoading(true);
    try {
      const params: any = {
        page,
        limit,
        sort: 'block_number',
        order: 'desc'
      };

      // Add filter parameters if set
      if (startBlock) params.start_block = startBlock;
      if (endBlock) params.end_block = endBlock;
      if (minTxCount) params.min_tx_count = minTxCount;

      const response = await axios.get<ListResponse>('http://localhost:11100/api/transactions', {
        params
      });
      setData(response.data.data);
      setTotal(response.data.total);
    } catch (error) {
      message.error('Failed to fetch transactions');
      console.error(error);
    } finally {
      setLoading(false);
    }
  };

  const copyToClipboard = (text: string) => {
    navigator.clipboard.writeText(text);
    message.success('Copied to clipboard');
  };

  const copySelectedToAddresses = () => {
    const selectedAddresses = data
      .filter((tx) => selectedRowKeys.includes(tx.id))
      .map((tx) => tx.to_address);

    if (selectedAddresses.length === 0) {
      message.warning('Please select transactions first');
      return;
    }

    const uniqueAddresses = Array.from(new Set(selectedAddresses));
    const addressText = uniqueAddresses.join('\n');

    navigator.clipboard.writeText(addressText);
    message.success(`Copied ${uniqueAddresses.length} unique To addresses (from ${selectedAddresses.length} selected)`);
  };

  // Calculate unique To addresses count from selected rows
  const getUniqueToAddressCount = () => {
    const selectedAddresses = data
      .filter((tx) => selectedRowKeys.includes(tx.id))
      .map((tx) => tx.to_address);
    return new Set(selectedAddresses).size;
  };

  const handleCheckboxChange = (id: number, checked: boolean) => {
    if (checked) {
      setSelectedRowKeys([...selectedRowKeys, id]);
    } else {
      setSelectedRowKeys(selectedRowKeys.filter(key => key !== id));
    }
  };

  const handleSelectAll = (checked: boolean) => {
    if (checked) {
      setSelectedRowKeys(data.map(tx => tx.id));
    } else {
      setSelectedRowKeys([]);
    }
  };

  const shortenAddress = (address: string) => {
    if (!address) return '';
    return `${address.slice(0, 6)}...${address.slice(-8)}`;
  };

  const formatValue = (value: string) => {
    const bnbValue = parseFloat(value) / 1e18;
    return `${bnbValue.toFixed(8)} BNB`;
  };

  // Calculate rowSpan for block numbers
  const calculateRowSpan = (data: Transaction[]) => {
    const blockMap = new Map<number, number>();
    data.forEach((tx) => {
      blockMap.set(tx.block_number, (blockMap.get(tx.block_number) || 0) + 1);
    });
    return blockMap;
  };

  const columns: ColumnsType<Transaction> = [
    {
      title: 'Block',
      dataIndex: 'block_number',
      key: 'block_number',
      width: 120,
      render: (block: number, record: Transaction, index: number) => {
        const blockMap = calculateRowSpan(data);
        const firstIndex = data.findIndex(tx => tx.block_number === block);

        if (index === firstIndex) {
          return {
            children: (
              <Link href={`https://bscscan.com/block/${block}`} target="_blank">
                {block}
              </Link>
            ),
            props: {
              rowSpan: blockMap.get(block) || 1,
            },
          };
        }
        return {
          children: null,
          props: {
            rowSpan: 0,
          },
        };
      },
    },
    {
      title: 'Age',
      dataIndex: 'timestamp',
      key: 'timestamp',
      width: 150,
      render: (timestamp: number, record: Transaction, index: number) => {
        const blockMap = calculateRowSpan(data);
        const firstIndex = data.findIndex(tx => tx.block_number === record.block_number);

        const time = moment.unix(timestamp);
        if (index === firstIndex) {
          return {
            children: (
              <Tooltip title={time.format('YYYY-MM-DD HH:mm:ss')}>
                {time.fromNow()}
              </Tooltip>
            ),
            props: {
              rowSpan: blockMap.get(record.block_number) || 1,
            },
          };
        }
        return {
          children: null,
          props: {
            rowSpan: 0,
          },
        };
      },
    },
    {
      title: 'Parent Transaction Hash',
      dataIndex: 'transaction_hash',
      key: 'transaction_hash',
      width: 200,
      render: (hash: string) => (
        <div className="hash-cell">
          <Link href={`https://bscscan.com/tx/${hash}`} target="_blank">
            {shortenAddress(hash)}
          </Link>
          <Button
            type="text"
            size="small"
            icon={<CopyOutlined />}
            onClick={() => copyToClipboard(hash)}
          />
        </div>
      ),
    },
    {
      title: 'Type',
      dataIndex: 'transaction_type',
      key: 'transaction_type',
      width: 100,
      render: (type: string) => <Tag>{type}</Tag>,
    },
    {
      title: 'From',
      dataIndex: 'from_address',
      key: 'from_address',
      width: 180,
      render: (address: string) => (
        <Text code>{shortenAddress(address)}</Text>
      ),
    },
    {
      title: '',
      key: 'arrow',
      width: 50,
      render: () => <ArrowRightOutlined style={{ color: '#1890ff' }} />,
    },
    {
      title: () => (
        <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
          <Checkbox
            checked={selectedRowKeys.length === data.length && data.length > 0}
            indeterminate={selectedRowKeys.length > 0 && selectedRowKeys.length < data.length}
            onChange={(e) => handleSelectAll(e.target.checked)}
          />
          <span>To</span>
          <Button
            type="primary"
            size="small"
            icon={<CopyOutlined />}
            onClick={copySelectedToAddresses}
            disabled={selectedRowKeys.length === 0}
            title={`Copy ${getUniqueToAddressCount()} unique To addresses from ${selectedRowKeys.length} selected transactions`}
          >
            {selectedRowKeys.length > 0 ? `(${selectedRowKeys.length}/${getUniqueToAddressCount()})` : 'Copy'}
          </Button>
        </div>
      ),
      dataIndex: 'to_address',
      key: 'to_address',
      width: 300,
      render: (address: string, record: Transaction) => (
        <div className="address-cell">
          <Checkbox
            checked={selectedRowKeys.includes(record.id)}
            onChange={(e) => handleCheckboxChange(record.id, e.target.checked)}
          />
          <Text code>{shortenAddress(address)}</Text>
          <Button
            type="text"
            size="small"
            icon={<CopyOutlined />}
            onClick={() => copyToClipboard(address)}
          />
        </div>
      ),
    },
    {
      title: 'Amount',
      dataIndex: 'value',
      key: 'value',
      width: 180,
      align: 'right',
      render: (value: string) => (
        <Text strong style={{ color: '#1890ff' }}>
          {formatValue(value)}
        </Text>
      ),
    },
  ];

  return (
    <div className="transaction-list-container">
      <h1>BSC Internal Transactions</h1>

      {/* Filter section */}
      <Card style={{ marginBottom: 16 }}>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Space wrap>
            <Input
              placeholder="Start Block"
              value={startBlock}
              onChange={(e) => setStartBlock(e.target.value)}
              style={{ width: 150 }}
              type="number"
            />
            <Input
              placeholder="End Block"
              value={endBlock}
              onChange={(e) => setEndBlock(e.target.value)}
              style={{ width: 150 }}
              type="number"
            />
            <Input
              placeholder="Min Tx Count/Block"
              value={minTxCount}
              onChange={(e) => setMinTxCount(e.target.value)}
              style={{ width: 180 }}
              type="number"
            />
            <Button
              type="primary"
              icon={<SearchOutlined />}
              onClick={() => {
                setCurrentPage(1);
                fetchTransactions(1, pageSize);
              }}
            >
              Search
            </Button>
            <Button
              onClick={() => {
                setStartBlock('');
                setEndBlock('');
                setMinTxCount('');
                setCurrentPage(1);
              }}
            >
              Reset
            </Button>
          </Space>
          {(startBlock || endBlock || minTxCount) && (
            <Text type="secondary">
              Filters:
              {startBlock && ` Block >= ${startBlock}`}
              {endBlock && ` Block <= ${endBlock}`}
              {minTxCount && ` Min ${minTxCount} tx/block`}
            </Text>
          )}
        </Space>
      </Card>

      <Table
        columns={columns}
        dataSource={data}
        rowKey="id"
        loading={loading}
        pagination={{
          current: currentPage,
          pageSize: pageSize,
          total: total,
          showSizeChanger: true,
          pageSizeOptions: ['10', '20', '50', '100', '200', '500', '1000'],
          showTotal: (total) => `Total ${total} transactions`,
          onChange: (page, size) => {
            setCurrentPage(page);
            setPageSize(size);
            setSelectedRowKeys([]); // Clear selection on page change
          },
        }}
      />
    </div>
  );
};

export default TransactionList;
