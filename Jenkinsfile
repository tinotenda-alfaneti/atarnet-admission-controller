pipeline {
  agent any

  environment {
    GITHUB_USER     = "tinotenda-alfaneti"
    REPO_NAME       = "${env.JOB_NAME.split('/')[1]}"
    IMAGE_NAME      = "tinorodney/${REPO_NAME}"
    TAG             = "v${env.BUILD_NUMBER}"
    APP_NAME        = "${REPO_NAME}"
    NAMESPACE       = "${REPO_NAME}-ns"
    SOURCE_NS       = "test-ns"
    KUBECONFIG_CRED = "kubeconfigglobal"
    PATH            = "$WORKSPACE/bin:$PATH"
  }

  stages {

    stage('Checkout Code') {
      steps {
        echo "Checking out ${REPO_NAME}..."
        checkout scm
        sh 'mkdir -p $WORKSPACE/bin'
      }
    }

    stage('Install Tools') {
      steps {
        sh '''
          echo "Installing kubectl & Go..."
          ARCH=$(uname -m)
          case "$ARCH" in
              x86_64)   KARCH=amd64 ;;
              aarch64)  KARCH=arm64 ;;
              armv7l)   KARCH=armv7 ;;
              *) echo "Unsupported arch: $ARCH" && exit 1 ;;
          esac

          # Kubectl
          VER=$(curl -s https://storage.googleapis.com/kubernetes-release/release/stable.txt)
          curl -sLO https://storage.googleapis.com/kubernetes-release/release/${VER}/bin/linux/${KARCH}/kubectl
          chmod +x kubectl && mv kubectl $WORKSPACE/bin/

          # Go
          GO_VERSION=1.24.0
          case "$ARCH" in
            x86_64)  GO_ARCH=amd64 ;;
            aarch64) GO_ARCH=arm64 ;;
            arm64)   GO_ARCH=arm64 ;;
            armv7l)  GO_ARCH=armv6l ;;
            *) echo "Unsupported architecture: $ARCH" && exit 1 ;;
          esac

          curl -sSLo go.tar.gz https://go.dev/dl/go${GO_VERSION}.linux-${GO_ARCH}.tar.gz
          rm -rf "$WORKSPACE/go"
          tar -C "$WORKSPACE" -xzf go.tar.gz
          rm go.tar.gz
        '''
      }
    }

    stage('Unit Tests') {
      steps {
        sh '''
          export PATH="$WORKSPACE/go/bin:$PATH"
          go version
          go test ./...
        '''
      }
    }

    stage('Build Image') {
      steps {
        sh '''
          make build IMAGE=${IMAGE_NAME}:${TAG}
        '''
      }
    }

    stage('Verify Cluster Access') {
      steps {
        withCredentials([file(credentialsId: "${KUBECONFIG_CRED}", variable: 'KUBECONFIG_FILE')]) {
          sh '''
            echo "Setting up kubeconfig..."
            mkdir -p $WORKSPACE/.kube
            cp "$KUBECONFIG_FILE" $WORKSPACE/.kube/config
            chmod 600 $WORKSPACE/.kube/config
            export KUBECONFIG=$WORKSPACE/.kube/config
            $WORKSPACE/bin/kubectl cluster-info
          '''
        }
      }
    }

    stage('Deploy Webhook') {
      steps {
        withCredentials([file(credentialsId: "${KUBECONFIG_CRED}", variable: 'KUBECONFIG_FILE')]) {
          sh '''
            export KUBECONFIG=$WORKSPACE/.kube/config
            make deploy KUBECTL=$WORKSPACE/bin/kubectl
          '''
        }
      }
    }

    stage('Test Admission') {
      steps {
        withCredentials([file(credentialsId: "${KUBECONFIG_CRED}", variable: 'KUBECONFIG_FILE')]) {
          sh '''
            export KUBECONFIG=$WORKSPACE/.kube/config
            make test KUBECTL=$WORKSPACE/bin/kubectl
          '''
        }
      }
    }

  }

  post {
    success {
      echo "✅ Pipeline completed successfully."
    }
    failure {
      echo "❌ Pipeline failed."
    }
    always {
      cleanWs()
    }
  }
}
